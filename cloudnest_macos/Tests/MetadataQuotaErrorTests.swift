import Foundation
import Testing
@testable import CloudNestCore

private final class QuantityErrorProtocol: URLProtocol, @unchecked Sendable {
    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func startLoading() {
        let variant = request.url!.lastPathComponent
        var status = 507
        var resource = variant
        if variant == "wrong-status" { status = 400; resource = "file_entries" }
        var headers = ["Content-Type":"application/json"]
        if ["file_entries","file_versions","retained_upload_tasks","active_upload_tasks","wrong-status"].contains(variant) {
            headers["X-CloudNest-Quota-Resource"] = resource
        }
        if variant == "stalled-header" { headers["X-CloudNest-Quota-Resource"] = "file_entries" }
        if variant == "unknown-header" { headers["X-CloudNest-Quota-Resource"] = "unexpected_resource" }
        if variant == "duplicate-header" { headers["X-CloudNest-Quota-Resource"] = "file_entries, file_versions" }
        if variant == "body-only" { resource = "file_entries" }
        var payload = try! JSONSerialization.data(withJSONObject: ["code":"metadata_quota_exceeded","resource":resource,"error":"untrusted error text must never be shown"])
        if variant == "oversized" { payload = Data(repeating: 32, count: 8192) }
        if variant == "legacy" { payload = Data(#"{"error":"storage quota exceeded"}"#.utf8) }
        client?.urlProtocol(self, didReceive: HTTPURLResponse(url:request.url!,statusCode:status,httpVersion:nil,headerFields:headers)!, cacheStoragePolicy:.notAllowed)
        if variant.hasPrefix("stalled-") { return }
        client?.urlProtocol(self, didLoad:payload)
        client?.urlProtocolDidFinishLoading(self)
    }
    override func stopLoading() {}
}

@Suite struct MetadataQuotaErrorTests {
    private func api() -> ServerAPI {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [QuantityErrorProtocol.self]
        return ServerAPI(configuration:configuration)
    }

    @Test func recognizedQuantitiesProduceSpecificActionableErrors() async throws {
        let api = api(), origin = try ServerOrigin("https://quantity-errors.test")
        for (raw, resource) in [("file_entries",MetadataQuotaResource.fileEntries),("file_versions",.fileVersions),("retained_upload_tasks",.retainedUploadTasks),("active_upload_tasks",.activeUploadTasks)] {
            do {
                let _: ServerAPI.EmptyResponse = try await api.request(origin,"api/"+raw,token:"fixture")
                Issue.record("Quantity refusal was accepted as success")
            } catch {
                #expect(error as? ServerError == .metadataQuota(resource))
                #expect(error.localizedDescription.contains("数量") && !error.localizedDescription.contains("存储空间"))
                #expect(!error.localizedDescription.contains("untrusted"))
            }
        }
    }

    @Test func unknownLegacyAndOversizedErrorsKeepTheGenericCapacityFallback() async throws {
        let api = api(), origin = try ServerOrigin("https://quantity-errors.test")
        for variant in ["legacy","body-only","unknown-header","duplicate-header","oversized"] {
            await #expect(throws:ServerError.capacityExceeded) {
                let _: ServerAPI.EmptyResponse = try await api.request(origin,"api/"+variant,token:"fixture")
            }
        }
        await #expect(throws:ServerError.metadataQuota(.fileEntries)) {
            let _: ServerAPI.EmptyResponse = try await api.request(origin,"api/file_entries",token:"fixture",maximumBytes:1)
        }
        await #expect(throws:ServerError.invalidOperation) {
            let _: ServerAPI.EmptyResponse = try await api.request(origin,"api/wrong-status",token:"fixture")
        }
    }

    @Test func longTransferErrorsNeverWaitForAnErrorBody() async throws {
        let api = api(), origin = try ServerOrigin("https://quantity-errors.test")
        for (variant, expected) in [("stalled-header",ServerError.metadataQuota(.fileEntries)),("stalled-legacy",.capacityExceeded)] {
            let pending = Task {
                let _: ServerAPI.EmptyResponse = try await api.request(origin,"api/"+variant,token:"fixture",transfer:true)
            }
            // Old body-reading behavior would stall on the transfer session's
            // long resource timeout. The watchdog makes that a bounded failure,
            // never a successful quota error or a CI job that waits for hours.
            let watchdog = Task {
                do { try await Task.sleep(for:.seconds(2)); pending.cancel() }
                catch {}
            }
            do { try await pending.value; Issue.record("HTTP 507 was accepted") }
            catch { #expect(error as? ServerError == expected) }
            watchdog.cancel()
            await watchdog.value
        }
    }
}
