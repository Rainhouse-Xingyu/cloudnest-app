import Foundation
import ImageIO
import Testing
@testable import CloudNestCore

private struct SearchPageFixture: Decodable {
    let origin: String; let certificate: String; let username: String; let password: String
    let photos: [Int64]; let movies: [Int64]
}
private final class SearchPageVault: SessionVault {
    private var saved: SavedSession?
    func read() throws -> SavedSession? { saved }
    func write(_ value: SavedSession) throws { saved = value }
    func clear() throws { saved = nil }
}

extension RealBackendTests {
    @Test(.enabled(if:ProcessInfo.processInfo.environment["CLOUDNEST_SWIFT_SEARCH_PAGE_FIXTURE"] != nil))
    @MainActor func realBackendSearchPages() async throws {
        let path = try #require(ProcessInfo.processInfo.environment["CLOUDNEST_SWIFT_SEARCH_PAGE_FIXTURE"])
        let f = try JSONDecoder().decode(SearchPageFixture.self,from:Data(contentsOf:URL(fileURLWithPath:path)))
        let delegate = try FixtureTLSDelegate(der:Data(contentsOf:URL(fileURLWithPath:f.certificate)))
        let transport = URLSession(configuration:.ephemeral,delegate:delegate,delegateQueue:nil)
        defer { transport.invalidateAndCancel() }
        let session = SessionState(api:ServerAPI(session:transport,delegate:delegate),vault:SearchPageVault())
        await session.restore(); await session.signIn(server:f.origin,username:f.username,password:f.password)
        #expect(session.account != nil)
        let gallery = PhotoState(session:session)
        await gallery.load(try PhotoQuery(name:"Paged-"))
        #expect(gallery.page?.mode == .keyset && gallery.page?.total == nil)
        #expect(gallery.page?.items.map(\.id) == Array(f.photos[0..<50]) && gallery.thumbnails.count == 50)
        let source = try #require(gallery.thumbnails.values.first)
        #expect(CGImageSourceCreateWithData(source as CFData,nil) != nil)
        let still = try #require(gallery.page?.items.first)
        await gallery.next()
        #expect(gallery.page?.page == 2 && gallery.page?.items.map(\.id) == Array(f.photos[50..<100]) && gallery.thumbnails.count == 50)
        await gallery.previous()
        #expect(gallery.page?.page == 1 && gallery.page?.items.map(\.id) == Array(f.photos[0..<50]))
        await gallery.next(); await gallery.next()
        #expect(gallery.page?.page == 3 && gallery.page?.items.map(\.id) == Array(f.photos[100..<127]) && gallery.thumbnails.count == 27 && gallery.page?.hasNext == false)
        await gallery.load(try PhotoQuery(name:"Paged-126"))
        #expect(gallery.page?.items.map(\.id) == [f.photos[126]] && gallery.page?.hasNext == false)
        let binding = LivePhotoBindingState(session:session,image:still)
        await binding.load(try PhotoQuery(name:"Motion-Paged-"))
        #expect(binding.page?.mode == .keyset && binding.page?.items.map(\.id) == Array(f.movies[0..<50]))
        await binding.next()
        #expect(binding.page?.items.map(\.id) == Array(f.movies[50..<55]) && binding.page?.hasNext == false)
        await binding.previous()
        #expect(binding.page?.page == 1 && binding.page?.items.map(\.id) == Array(f.movies[0..<50]))
        binding.discard()
        await gallery.load(try PhotoQuery(name:"Paged-"))
        try await session.renameFile(id:f.photos[49],name:"Paged-anchor-renamed.jpg")
        await gallery.next()
        #expect(gallery.page == nil && gallery.thumbnails.isEmpty && gallery.error != nil && session.account != nil)
        gallery.discard()
    }
}
