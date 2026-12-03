import Foundation

struct MediaSearchPage: Sendable {
    let items: [FileItem]
    let mode: FileListingMode
    let nextCursor: String?
    let total: Int64?
}

// Keep only navigation tokens, never prior rows/thumbnails. A refresh returns
// to the first page; backward navigation retains at most 128 prior starts.
struct MediaPageNavigation {
    private(set) var mode: FileListingMode?
    private var starts: [Int: String] = [:]
    func cursor(for page: Int) throws -> String? {
        guard page > 0 else { throw ServerError.invalidOperation }
        if page == 1 || mode == .legacy { return nil }
        guard mode == .keyset, let token = starts[page] else { throw ServerError.invalidOperation }
        return token
    }
    func canPrevious(from page: Int) -> Bool {
        page > 1 && (page == 2 || mode == .legacy || starts[page - 1] != nil)
    }
    mutating func accept(page: Int, mode value: FileListingMode, next: String?) throws {
        guard mode == nil || mode == value else { throw ServerError.invalidResponse }
        mode = value
        starts = starts.filter { $0.key >= max(2,page - 127) && $0.key <= page }
        if let next { starts[page + 1] = next }
    }
}

extension ServerAPI {
    func mediaSearchPage(_ origin: ServerOrigin, token: String, query: PhotoQuery, media: String,
                         page: Int, cursor: String?, mode: FileListingMode?) async throws -> MediaSearchPage {
        struct Response: Decodable {
            struct Pagination: Decodable {
                let mode: String?; let has_more: Bool?; let next_cursor: String?
                let page: Int?; let limit: Int?; let total: Int64?
            }
            let items: [FileItem]?; let media_kind: String?; let pagination: Pagination
        }
        guard page > 0, page <= Int.max / 50, cursor.map(Self.validFileCursor) ?? true,
              cursor == nil || mode == .keyset else { throw ServerError.invalidOperation }
        var values = [URLQueryItem(name:"media_kind",value:media),URLQueryItem(name:"name",value:query.name),
                      URLQueryItem(name:"limit",value:"50")]
        if mode == .keyset || mode == nil && page == 1 {
            values.append(URLQueryItem(name:"cursor_mode",value:"1"))
            if let cursor { values.append(URLQueryItem(name:"cursor",value:cursor)) }
            else { values.append(URLQueryItem(name:"page",value:"1")) }
        } else { values.append(URLQueryItem(name:"page",value:String(page))) }
        let wire: Response = try await request(origin,"api/files/search",token:token,query:values,maximumBytes:256*1024)
        let rows = wire.items ?? [], p = wire.pagination
        guard wire.media_kind == media, rows.count <= 50, Set(rows.map(\.id)).count == rows.count else { throw ServerError.invalidResponse }
        if let declared = p.mode {
            guard mode != .legacy, declared == "keyset-v1", p.limit == 50,
                  p.page == nil, p.total == nil, let more = p.has_more else { throw ServerError.invalidResponse }
            if more {
                guard rows.count == 50, let next = p.next_cursor, Self.validFileCursor(next), next != cursor else { throw ServerError.invalidResponse }
                return MediaSearchPage(items:rows,mode:.keyset,nextCursor:next,total:nil)
            }
            guard p.next_cursor?.isEmpty ?? true else { throw ServerError.invalidResponse }
            return MediaSearchPage(items:rows,mode:.keyset,nextCursor:nil,total:nil)
        }
        guard mode != .keyset, cursor == nil, p.has_more == nil, p.next_cursor == nil,
              p.page == page, p.limit == 50, let total = p.total, total >= 0,
              Int64(rows.count) <= total, !rows.isEmpty || Int64(page - 1) * 50 >= total else { throw ServerError.invalidResponse }
        return MediaSearchPage(items:rows,mode:.legacy,nextCursor:nil,total:total)
    }
}
