import Foundation
import Observation

@MainActor
@Observable
final class FileBrowserState {
    private(set) var items: [FileItem] = []
    private(set) var folders: [FileItem] = []
    private(set) var busy = false
    private(set) var error: String?
    private(set) var loaded = false
    private(set) var nextCursor: String?
    var selection: Set<Int64> = []
    var filter = ""
    var sortOrder = [KeyPathComparator(\FileItem.filename, comparator: .localizedStandard)]
    let recycleBin: Bool
    let root: FileBrowserRoot
    let directoriesOnly: Bool
    private let session: SessionState
    private let identity: TransferIdentity?
    private var mode: FileListingMode?
    private var loadedQuery: FileListingQuery?
    private var inflightQuery: FileListingQuery?
    private var revision = UUID()
    private var request: Task<FileListingPage, any Error>?
    private var mutating = false
    private var pendingQueryReload = false

    var parentID: Int64 { folders.last?.id ?? root.id }
    var title: String { recycleBin ? "回收站" : folders.last?.filename ?? root.title }
    var selectedItems: [FileItem] { visibleItems.filter { selection.contains($0.id) } }
    var visibleItems: [FileItem] {
        if mode == .legacy {
            return items.filter { (!directoriesOnly || $0.isDirectory) && (filter.isEmpty || $0.filename.localizedStandardContains(filter)) }.sorted(using: sortOrder)
        }
        return items
    }

    var hasMore: Bool { nextCursor != nil }
    var query: FileListingQuery { listingQuery(folders: folders, name: filter) }

    init(session: SessionState, recycleBin: Bool, root: FileBrowserRoot = .personal, directoriesOnly: Bool = false) {
        self.session = session
        identity = session.transferIdentity
        self.recycleBin = recycleBin
        self.root = root
        self.directoriesOnly = directoriesOnly
    }

    func reload() async { await load(folders: folders) }

    func reloadForQueryChange() async {
        guard !mutating else { pendingQueryReload = true; return }
        if loaded && mode == .legacy && error == nil { return }
        guard query != loadedQuery || error != nil || !loaded else { busy = false; return }
        guard query != inflightQuery else { return }
        await load(folders: folders, force: false)
    }

    func queryDidChange() {
        if mode == .legacy && loaded && error == nil {
            selection.formIntersection(Set(visibleItems.map(\.id)))
            return
        }
        guard !mutating else { pendingQueryReload = true; selection.removeAll(); return }
        if query == inflightQuery { return }
        cancelListing()
        selection.removeAll()
        if query != loadedQuery { busy = true }
    }

    func loadMore() async {
        guard !busy, hasMore, query == loadedQuery else { return }
        await load(folders: folders, append: true)
    }

    func cancelListing() {
        revision = UUID()
        request?.cancel()
        request = nil
        inflightQuery = nil
        if !mutating { busy = false }
    }

    func open(_ item: FileItem) async {
        guard item.isDirectory, !recycleBin else { return }
        await load(folders: folders + [item])
    }

    func navigate(to depth: Int) async {
        guard (0...folders.count).contains(depth) else { return }
        await load(folders: Array(folders.prefix(depth)))
    }

    func createFolder(name: String) async {
        await mutate {
            try await self.session.createFolder(name: name, parentID: self.parentID)
        }
    }

    func rename(_ item: FileItem, name: String) async {
        await mutate { try await self.session.renameFile(id: item.id, name: name) }
    }

    func trashSelected() async {
        guard !busy, !recycleBin else { return }
        guard root.canWrite else { error = ServerError.forbidden.localizedDescription; return }
        let ids = selectedItems.map(\.id)
        guard !ids.isEmpty else { return }
        busy = true
        mutating = true
        error = nil
        do {
            try checkIdentity()
            let result = try await session.trashFiles(ids: ids)
            busy = false
            mutating = false
            pendingQueryReload = false
            await reload()
            if !result.failed.isEmpty {
                selection = Set(result.failed.keys.compactMap(Int64.init)).intersection(Set(items.map(\.id)))
                error = "有 \(result.failed.count) 个项目未能移入回收站，请检查权限并刷新后重试。"
            }
        } catch {
            busy = false
            mutating = false
            if pendingQueryReload { pendingQueryReload = false; await reload() }
            self.error = message(error)
        }
    }

    func restoreSelected() async {
        guard !busy, recycleBin else { return }
        // Restoring a parent also restores its descendants. Select one root per request.
        guard let item = selectedItems.first, selectedItems.count == 1 else { return }
        await mutate { try await self.session.restoreFile(id: item.id) }
    }

    func relocate(ids: [Int64], parentID: Int64, copy: Bool) async {
        await mutate { try await self.session.relocateFiles(ids: ids, parentID: parentID, copy: copy) }
    }

    private func listingQuery(folders next: [FileItem], name: String) -> FileListingQuery {
        let comparator = sortOrder.first
        let field: FileSortField
        if comparator?.keyPath == \FileItem.size { field = .size }
        else if comparator?.keyPath == \FileItem.updateTime { field = .modified }
        else { field = .name }
        return FileListingQuery(parentID: next.last?.id ?? root.id, recycleBin: recycleBin,
                                directoriesOnly: directoriesOnly, name: name, sort: field,
                                descending: comparator?.order == .reverse)
    }

    private func load(folders next: [FileItem], append: Bool = false, force: Bool = true) async {
        guard !mutating else { pendingQueryReload = true; return }
        let changedDirectory = folders.map(\.id) != next.map(\.id)
        let desired = listingQuery(folders: next, name: changedDirectory ? "" : filter)
        if !force && desired == inflightQuery { return }
        if append && (nextCursor == nil || desired != loadedQuery) { return }
        let initialCursor = append ? nextCursor : nil
        let pages = !append && !changedDirectory && desired == loadedQuery ? max(1, (items.count + desired.limit - 1) / desired.limit) : 1
        cancelListing()
        let current = revision
        busy = true
        error = nil
        inflightQuery = desired
        defer {
            if current == revision {
                busy = false
                inflightQuery = nil
                request = nil
            }
        }
        let task = Task { [session, identity] in
            try session.requireTransferIdentity(identity)
            var rows: [FileItem] = []
            var seen: Set<Int64> = []
            var cursor = initialCursor
            var mode: FileListingMode?
            for _ in 0..<pages {
                try Task.checkCancellation()
                let page = try await session.listFilePage(desired, cursor: cursor)
                try Task.checkCancellation()
                try session.requireTransferIdentity(identity)
                if let mode, mode != page.mode { throw ServerError.invalidResponse }
                mode = page.mode
                for item in page.items {
                    guard seen.insert(item.id).inserted else { throw ServerError.conflict }
                    rows.append(item)
                }
                cursor = page.nextCursor
                if cursor == nil { break }
            }
            return FileListingPage(items: rows, nextCursor: cursor, mode: mode ?? .keyset)
        }
        request = task
        do {
            let page = try await withTaskCancellationHandler { try await task.value } onCancel: { task.cancel() }
            guard current == revision else { return }
            try Task.checkCancellation()
            try checkIdentity()
            if append {
                let existing = Set(items.map(\.id))
                guard !page.items.contains(where: { existing.contains($0.id) }) else { throw ServerError.conflict }
                items.append(contentsOf: page.items)
            } else {
                folders = next
                items = page.items
                if changedDirectory { selection.removeAll(); filter = "" }
            }
            mode = page.mode
            nextCursor = page.nextCursor
            loadedQuery = desired
            loaded = true
            selection.formIntersection(Set(visibleItems.map(\.id)))
        } catch {
            guard current == revision else { return }
            if error is CancellationError || (error as? URLError)?.code == .cancelled && task.isCancelled { return }
            items = []
            selection.removeAll()
            nextCursor = nil
            loadedQuery = nil
            loaded = true
            self.error = error as? ServerError == .conflict ? "目录内容已发生变化，请刷新后重试。" : message(error)
        }
    }

    private func mutate(_ operation: () async throws -> Void) async {
        guard !busy else { return }
        guard root.canWrite else { error = ServerError.forbidden.localizedDescription; return }
        busy = true
        mutating = true
        error = nil
        do {
            try checkIdentity()
            try await operation()
            busy = false
            mutating = false
            pendingQueryReload = false
            await reload()
        } catch {
            busy = false
            mutating = false
            if pendingQueryReload { pendingQueryReload = false; await reload() }
            self.error = message(error)
        }
    }

    private func message(_ error: any Error) -> String {
        (error as? ServerError)?.localizedDescription ?? "无法完成文件操作，请检查连接后重试。"
    }

    private func checkIdentity() throws {
        try session.requireTransferIdentity(identity)
    }
}
