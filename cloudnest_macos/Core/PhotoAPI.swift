import Foundation

struct PhotoQuery: Equatable, Sendable {
    let name: String
    init(name: String = "") throws {
        let value = name.trimmingCharacters(in:.whitespacesAndNewlines)
        guard value.utf8.count <= 200, value.rangeOfCharacter(from:.controlCharacters) == nil else { throw ServerError.invalidOperation }
        self.name = value
    }
}

struct PhotoPage: Sendable {
    let query: PhotoQuery
    let page: Int
    let total: Int64?
    let items: [FileItem]
    let mode: FileListingMode
    let nextCursor: String?
    var hasNext: Bool { mode == .keyset ? nextCursor != nil : Int64(page) * 50 < (total ?? 0) }
    var countDescription: String { total.map { "当前查询 \($0) 项" } ?? "本页 \(items.count) 项" }
}

enum PhotoContract {
    static let imageTypes: Set<String> = ["jpg","jpeg","png","gif","webp","heic","heif","tif","tiff","bmp","avif"]
    static func valid(_ file: FileItem) -> Bool {
        let ext = (file.filename as NSString).pathExtension.lowercased()
        return file.id > 0 && file.parentID >= 0 && file.isFolder == 0 && file.size >= 0 && file.currentVersion > 0
            && !file.filename.isEmpty && file.filename.utf8.count <= 1024
            && URL(fileURLWithPath:file.filename).lastPathComponent == file.filename
            && !file.filename.utf8.contains(0) && imageTypes.contains(ext)
            && (file.fileType.isEmpty || imageTypes.contains(file.fileType.lowercased()))
            && (file.userID.map { $0 > 0 } ?? true) && (file.workspaceID.map { $0 > 0 } ?? true)
    }
}

extension ServerAPI {
    func photos(_ origin: ServerOrigin, token: String, query: PhotoQuery, page: Int, cursor: String? = nil, mode: FileListingMode? = nil) async throws -> PhotoPage {
        let result = try await mediaSearchPage(origin,token:token,query:query,media:"image",page:page,cursor:cursor,mode:mode)
        guard result.items.allSatisfy(PhotoContract.valid) else { throw ServerError.invalidResponse }
        return PhotoPage(query:query,page:page,total:result.total,items:result.items,mode:result.mode,nextCursor:result.nextCursor)
    }
}
