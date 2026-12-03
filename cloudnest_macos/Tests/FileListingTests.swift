import Foundation
import Testing
@testable import CloudNestCore

// Protocol/state tests deliberately use synthetic replies. Real TLS/MySQL
// pagination is covered separately by realBackendFilePagination.
private final class ListingProtocol: URLProtocol, @unchecked Sendable {
    static let gate = ListingGate()
    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func stopLoading() { Self.gate.stopped(self) }
    override func startLoading() {
        guard let url = request.url else { return }
        let query = Dictionary(uniqueKeysWithValues: (URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems ?? []).map { ($0.name, $0.value ?? "") })
        if url.host == "cancel.test" && query["name"] == "hold" {
            Self.gate.started(self)
            return
        }
        var status = 200
        var result: [String: Any] = [:]
        if url.path == "/api/auth/me" {
            result = ["user": ["id": 17, "username": "listing", "is_admin": false]]
        } else if url.path == "/api/resource/health" || url.path == "/api/auth/logout" {
            result = ["message": "ok"]
        } else {
            let host = url.host ?? ""
            let cursor = query["cursor"]
            let start = cursor == nil ? 1 : 101
            let end = cursor == nil ? 100 : 127
            var ids = Array(start...end)
            if query["name"] == "tail" { ids = [127] }
            if query["order"] == "desc" { ids = [127, 126] }
            if host == "legacy.test" { ids = [2, 1] }
            if host == "duplicate.test", cursor != nil { ids = [100] }
            let items = ids.map { id -> [String: Any] in
                ["id": id, "filename": "Item-\(host == "legacy.test" ? id : 128 - id)", "parent_id": 0, "user_id": 17,
                 "is_folder": query["directories_only"] == "1" ? 1 : 0,
                 "size": id, "current_version": 1, "update_time": "2026-12-01T00:00:00Z", "file_type": "file"]
            }
            result = ["items": items]
            if host != "legacy.test" && !(host == "downgrade.test" && cursor != nil) {
                let more = cursor == nil && query["name"] == nil && query["order"] != "desc"
                result["pagination"] = ["mode": "keyset-v1", "has_more": more, "next_cursor": more ? "next.page" : ""]
            }
            if cursor != nil && host == "revoked.test" { status = 403 }
            if cursor != nil && host == "changed.test" { status = 409 }
            if host == "bad-parent.test" {
                result = ["items": [["id": 1, "filename": "Other", "parent_id": 99, "user_id": 17, "is_folder": 1, "size": 0, "current_version": 0, "update_time": "", "file_type": "folder"]],
                          "pagination": ["mode": "keyset-v1", "has_more": false, "next_cursor": ""]]
            }
        }
        let response = HTTPURLResponse(url: url, statusCode: status, httpVersion: nil, headerFields: ["Content-Type": "application/json"])!
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: (try? JSONSerialization.data(withJSONObject: result)) ?? Data())
        client?.urlProtocolDidFinishLoading(self)
    }
}

private final class ListingGate: @unchecked Sendable {
    private let lock = NSLock()
    private var pending: ObjectIdentifier?
    private var cancelled = false
    func started(_ value: ListingProtocol) {
        lock.lock(); defer { lock.unlock() }
        pending = ObjectIdentifier(value); cancelled = false
    }
    func stopped(_ value: ListingProtocol) {
        lock.lock(); defer { lock.unlock() }
        if pending == ObjectIdentifier(value) { cancelled = true }
    }
    var began: Bool { lock.lock(); defer { lock.unlock() }; return pending != nil }
    var didCancel: Bool { lock.lock(); defer { lock.unlock() }; return cancelled }
}

private final class ListingVault: SessionVault {
    var saved: SavedSession?
    init(_ host: String) { saved = SavedSession(server: "https://\(host)", token: "protocol-fixture") }
    func read() throws -> SavedSession? { saved }
    func write(_ session: SavedSession) throws { saved = session }
    func clear() throws { saved = nil }
}

@MainActor private func listingSession(_ host: String = "listing.test") async -> SessionState {
    let config = URLSessionConfiguration.ephemeral
    config.protocolClasses = [ListingProtocol.self]
    let state = SessionState(api: ServerAPI(configuration: config), vault: ListingVault(host))
    await state.restore()
    return state
}

@Test @MainActor func listingAppendsAndRefreshesLoadedWindow() async throws {
    let session = await listingSession()
    let browser = FileBrowserState(session: session, recycleBin: false)
    await browser.reload()
    #expect(browser.error == nil && browser.items.count == 100 && browser.hasMore)
    browser.selection = [100]
    await browser.loadMore()
    #expect(browser.items.count == 127 && !browser.hasMore && browser.selection == [100])
    // Deliberately opposite names: preserve server order instead of sorting a
    // loaded prefix locally. The transport fixture is not a SQL sort test.
    #expect(browser.visibleItems.map(\.id) == Array(1...127).map(Int64.init))
    browser.selection = [127]
    await browser.reload()
    #expect(browser.items.count == 127 && browser.selection == [127])
    browser.filter = "tail"
    browser.queryDidChange()
    await browser.reloadForQueryChange()
    #expect(browser.items.map(\.id) == [127] && browser.selection.isEmpty && !browser.hasMore)
    browser.filter = ""
    browser.sortOrder = [KeyPathComparator(\FileItem.size, order: .reverse)]
    browser.queryDidChange()
    await browser.reloadForQueryChange()
    #expect(browser.query.sort == .size && browser.query.descending)
    #expect(browser.visibleItems.map(\.id) == [127, 126])
    await session.signOut()
    await browser.reload()
    #expect(browser.items.isEmpty && !browser.hasMore && browser.error != nil)
}

@Test @MainActor func listingRejectsBrokenContinuationAndClearsSensitiveRows() async {
    for host in ["duplicate.test", "downgrade.test", "revoked.test", "changed.test"] {
        let session = await listingSession(host)
        let browser = FileBrowserState(session: session, recycleBin: false)
        await browser.reload()
        #expect(browser.items.count == 100 && browser.hasMore)
        browser.selection = [1]
        await browser.loadMore()
        #expect(browser.error != nil && browser.items.isEmpty && browser.selection.isEmpty && !browser.hasMore)
        // A refresh starts a new window after a continuation rejection.
        await browser.reload()
        #expect(browser.error == nil && browser.items.count == 100)
    }
}

@Test @MainActor func listingValidatesParentAndUsesBoundedLegacyFallback() async {
    let bad = await listingSession("bad-parent.test")
    let invalid = FileBrowserState(session: bad, recycleBin: false)
    await invalid.reload()
    #expect(invalid.items.isEmpty && invalid.error == ServerError.invalidResponse.localizedDescription)
    let session = await listingSession("legacy.test")
    let legacy = FileBrowserState(session: session, recycleBin: false)
    await legacy.reload()
    #expect(legacy.visibleItems.map(\.id) == [1, 2] && !legacy.hasMore)
    legacy.selection = [1, 2]
    legacy.filter = "Item-2"
    legacy.queryDidChange()
    await legacy.reloadForQueryChange()
    #expect(legacy.visibleItems.map(\.id) == [2] && legacy.selection == [2])
    let picker = FileBrowserState(session: session, recycleBin: false, directoriesOnly: true)
    await picker.reload()
    #expect(picker.visibleItems.count == 2 && picker.visibleItems.allSatisfy(\.isDirectory))
}

@Test @MainActor func listingQueryChangeCancelsPendingTransport() async throws {
    let session = await listingSession("cancel.test")
    let browser = FileBrowserState(session: session, recycleBin: false)
    await browser.reload()
    browser.filter = "hold"
    browser.queryDidChange()
    let held = Task { await browser.reloadForQueryChange() }
    let deadline = ContinuousClock.now.advanced(by: .seconds(3))
    while !ListingProtocol.gate.began && ContinuousClock.now < deadline { try await Task.sleep(for: .milliseconds(5)) }
    #expect(ListingProtocol.gate.began)
    browser.filter = "tail"
    browser.queryDidChange()
    await browser.reloadForQueryChange()
    await held.value
    #expect(ListingProtocol.gate.didCancel)
    #expect(browser.items.map(\.id) == [127] && browser.error == nil && !browser.busy)
    // An onDisappear cancellation must not leave the next appearance disabled.
    browser.cancelListing()
    await browser.reload()
    #expect(browser.items.map(\.id) == [127] && !browser.busy)
}
