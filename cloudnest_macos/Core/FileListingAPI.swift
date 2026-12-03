import Foundation

enum FileSortField: String, Sendable, Hashable { case name, size, modified }
enum FileListingMode: Sendable, Equatable { case keyset, legacy }

struct FileListingQuery: Sendable, Hashable {
    var parentID: Int64
    var recycleBin = false
    var directoriesOnly = false
    var name = ""
    var sort: FileSortField = .name
    var descending = false
    var limit = 100
}

struct FileListingPage: Sendable {
    let items: [FileItem]
    let nextCursor: String?
    let mode: FileListingMode
}

private struct FileListingWire: Decodable {
    let items: [FileItem]?
    let pagination: Pagination?
    struct Pagination: Decodable {
        let mode: String
        let hasMore: Bool
        let nextCursor: String?
        enum CodingKeys: String, CodingKey { case mode; case hasMore = "has_more"; case nextCursor = "next_cursor" }
    }
}

extension ServerAPI {
    func filePage(_ origin: ServerOrigin, token: String, query: FileListingQuery, cursor: String?) async throws -> FileListingPage {
        guard query.parentID >= 0, (!query.recycleBin || query.parentID == 0), (1...200).contains(query.limit),
              query.name.utf8.count <= 1024, query.name.unicodeScalars.count <= 255,
              cursor.map(Self.validFileCursor) ?? true else { throw ServerError.invalidOperation }
        var values = [URLQueryItem(name: "cursor_mode", value: "1"),
                      URLQueryItem(name: "limit", value: String(query.limit)),
                      URLQueryItem(name: "sort", value: query.sort.rawValue),
                      URLQueryItem(name: "order", value: query.descending ? "desc" : "asc")]
        if !query.recycleBin { values.append(URLQueryItem(name: "parent_id", value: String(query.parentID))) }
        if query.directoriesOnly { values.append(URLQueryItem(name: "directories_only", value: "1")) }
        if !query.name.isEmpty { values.append(URLQueryItem(name: "name", value: query.name)) }
        if let cursor { values.append(URLQueryItem(name: "cursor", value: cursor)) }
        let path = query.recycleBin ? "api/files/recycle-bin" : "api/files"
        // Only a first response may negotiate a bounded legacy listing. Once a
        // server declares keyset support, later responses cannot downgrade it.
        let wire: FileListingWire = try await request(origin, path, token: token, query: values,
                                                      maximumBytes: cursor == nil ? 8 * 1024 * 1024 : 512 * 1024)
        let items = wire.items ?? []
        try FileItem.validateListing(items)
        if let meta = wire.pagination {
            guard meta.mode == "keyset-v1", items.count <= query.limit,
                  items.allSatisfy({ $0.userID != nil && (query.recycleBin || $0.parentID == query.parentID) &&
                      (!query.directoriesOnly || $0.isDirectory) }) else { throw ServerError.invalidResponse }
            if meta.hasMore {
                guard items.count == query.limit, let next = meta.nextCursor, Self.validFileCursor(next), next != cursor else {
                    throw ServerError.invalidResponse
                }
                return FileListingPage(items: items, nextCursor: next, mode: .keyset)
            }
            guard meta.nextCursor?.isEmpty ?? true else { throw ServerError.invalidResponse }
            return FileListingPage(items: items, nextCursor: nil, mode: .keyset)
        }
        guard cursor == nil, items.count <= 10000 else { throw ServerError.invalidResponse }
        return FileListingPage(items: items, nextCursor: nil, mode: .legacy)
    }

    private static func validFileCursor(_ value: String) -> Bool {
        !value.isEmpty && value.utf8.count <= 2048 && value.utf8.allSatisfy {
            (65...90).contains($0) || (97...122).contains($0) || (48...57).contains($0) || $0 == 45 || $0 == 95 || $0 == 46
        }
    }
}
