import Foundation
import Testing
@testable import CloudNestCore

private final class PaginationVault: SessionVault {
    var saved: SavedSession?
    func read() throws -> SavedSession? { saved }
    func write(_ value: SavedSession) throws { saved = value }
    func clear() throws { saved = nil }
}

extension RealBackendTests {
    // Included in TestMacOSClientSession's default realBackend filter, locally
    // and on both native CI runners. All 127 folders use the shipping API.
    @Test(.enabled(if: ProcessInfo.processInfo.environment["CLOUDNEST_SWIFT_ORIGIN"] != nil &&
                   ProcessInfo.processInfo.environment["CLOUDNEST_SWIFT_RESTRICTED"] == "0"))
    @MainActor func realBackendFilePagination() async throws {
        let env = ProcessInfo.processInfo.environment
        let origin = try ServerOrigin(#require(env["CLOUDNEST_SWIFT_ORIGIN"]))
        let delegate = try FixtureTLSDelegate(der: Data(contentsOf: URL(fileURLWithPath: try #require(env["CLOUDNEST_SWIFT_CERTIFICATE"]))))
        let transport = URLSession(configuration: .ephemeral, delegate: delegate, delegateQueue: nil)
        defer { transport.invalidateAndCancel() }
        let api = ServerAPI(session: transport, delegate: delegate)
        let vault = PaginationVault()
        let state = SessionState(api: api, vault: vault)
        await state.restore()
        await state.signIn(server: origin.url.absoluteString,
                           username: try #require(env["CLOUDNEST_SWIFT_USERNAME"]),
                           password: try #require(env["CLOUDNEST_SWIFT_PASSWORD"]))
        let saved = try #require(vault.saved)
        let parent = try await api.createFolder(origin, token: saved.token, name: "Pagination-\(UUID())", parentID: 0)
        var children: [FileItem] = []
        for index in (0..<127).reversed() {
            children.append(try await api.createFolder(origin, token: saved.token,
                name: String(format: "Page-%03d", index), parentID: parent.id))
        }
        let browser = FileBrowserState(session: state, recycleBin: false)
        await browser.open(parent)
        #expect(browser.error == nil && browser.items.count == 100 && browser.hasMore)
        #expect(browser.items.first?.filename == "Page-000" && browser.items.last?.filename == "Page-099")
        await browser.loadMore()
        #expect(browser.items.count == 127 && !browser.hasMore && Set(browser.items.map(\.id)).count == 127)
        #expect(browser.items.last?.filename == "Page-126")
        let tail = try #require(browser.items.last)
        browser.selection = [tail.id]
        await browser.reload()
        #expect(browser.items.count == 127 && browser.selection == [tail.id])
        browser.filter = "Page-126"
        browser.queryDidChange()
        await browser.reloadForQueryChange()
        #expect(browser.items.map(\.id) == [tail.id] && !browser.hasMore && browser.selection.isEmpty)
        browser.filter = ""
        browser.sortOrder = [KeyPathComparator(\FileItem.filename, order: .reverse)]
        browser.queryDidChange()
        await browser.reloadForQueryChange()
        #expect(browser.items.count == 100 && browser.items.first?.filename == "Page-126" && browser.items.last?.filename == "Page-027")
        await browser.loadMore()
        #expect(browser.items.count == 127 && browser.items.last?.filename == "Page-000")

        // A changed anchor invalidates the old continuation; the model must
        // discard that window and its selection, then recover by refreshing.
        browser.sortOrder = [KeyPathComparator(\FileItem.filename)]
        browser.queryDidChange()
        await browser.reloadForQueryChange()
        let anchor = try #require(browser.items.last)
        browser.selection = [anchor.id]
        try await state.renameFile(id: anchor.id, name: "Renamed-anchor")
        await browser.loadMore()
        #expect(browser.items.isEmpty && browser.selection.isEmpty && !browser.hasMore && browser.error != nil)
        await browser.reload()
        #expect(browser.items.count == 100 && browser.error == nil)

        let picker = FileBrowserState(session: state, recycleBin: false, directoriesOnly: true)
        await picker.open(parent)
        await picker.loadMore()
        #expect(picker.items.count == 127 && picker.items.allSatisfy(\.isDirectory) && !picker.hasMore)

        // Full recycle-bin enumeration through a tiny page size, including
        // other fixtures' rows, rather than assuming the first page is all.
        let removed = try await state.trashFiles(ids: children.prefix(7).map(\.id))
        #expect(removed.failed.isEmpty)
        var trashQuery = FileListingQuery(parentID: 0, recycleBin: true)
        trashQuery.limit = 2
        var cursor: String?
        var trashed: Set<Int64> = []
        repeat {
            let page = try await state.listFilePage(trashQuery, cursor: cursor)
            for row in page.items { #expect(trashed.insert(row.id).inserted) }
            cursor = page.nextCursor
        } while cursor != nil
        #expect(Set(children.prefix(7).map(\.id)).isSubset(of: trashed))
        await state.signOut()
        await picker.reload()
        #expect(picker.items.isEmpty && picker.error == ServerError.unauthorized.localizedDescription)
    }
}
