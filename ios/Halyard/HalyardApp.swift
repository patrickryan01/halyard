import SwiftUI

@main
struct HalyardApp: App {
    @StateObject private var model = Model()
    var body: some Scene {
        WindowGroup {
            RootView().environmentObject(model)
                .task { await model.start() }
                .onOpenURL { model.handle($0) }
        }
    }
}

struct Account: Identifiable, Hashable { let id: String; let kind: String; let email: String; let name: String }
struct Folder: Identifiable, Hashable { let id: String; let accountId: String; let name: String; let role: String; let unread: Int }
struct Thread: Identifiable, Hashable {
    let id: String; let accountId: String; let subject: String; let snippet: String; let people: String
    let date: Date; let count: Int; let unread: Int; let starred: Bool; let attach: Bool
}
struct Message: Identifiable, Hashable {
    let id: String; let accountId: String; let remoteId: String; let subject: String; let fromName: String; let fromEmail: String
    let to: [String]; let date: Date; let text: String; let html: String; let messageId: String; let attachments: [Attachment]
}
struct Attachment: Identifiable, Hashable { let id: String; let filename: String; let type: String; let size: Int }

private func s(_ v: Any?) -> String { (v as? String) ?? "" }
private let iso: ISO8601DateFormatter = { let f = ISO8601DateFormatter(); f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]; return f }()
private let iso2 = ISO8601DateFormatter()
private func date(_ v: Any?) -> Date { let x = s(v); return iso.date(from: x) ?? iso2.date(from: x) ?? .distantPast }
private func addr(_ v: Any?) -> String { guard let o = v as? [String: Any] else { return "" }; let n = s(o["name"]), e = s(o["email"]); return n.isEmpty ? e : "\(n) <\(e)>" }

enum Section: Hashable { case mail, files, pdf, scan, settings }

@MainActor
final class Model: ObservableObject {
    @Published var ready = false
    @Published var accounts: [Account] = []
    @Published var folders: [Folder] = []
    @Published var settings: [String: String] = [:]
    @Published var threads: [Thread] = []
    @Published var section: Section = .mail
    @Published var accountFilter = ""
    @Published var folderRole = "inbox"
    @Published var folderID = ""
    @Published var query = ""
    @Published var addingAccount = false
    @Published var message: String?
    @Published var pdf: PDFDoc?
    @Published var composing: Draft?
    @Published var hearthConnected = false
    private var seq = 0

    let core = CoreClient.shared

    func start() async {
        do { try core.start() } catch { message = error.localizedDescription; return }
        await refresh()
        ready = true
        if accounts.isEmpty { addingAccount = true }
        await reload()
        Task { await poll() }
    }

    func say(_ e: Error) { message = e.localizedDescription }

    func refresh() async {
        do {
            guard let st = try await core.get("/api/state") as? [String: Any] else { return }
            accounts = (st["accounts"] as? [[String: Any]] ?? []).map { Account(id: s($0["id"]), kind: s($0["kind"]), email: s($0["email"]), name: s($0["name"])) }
            folders = (st["folders"] as? [[String: Any]] ?? []).map { Folder(id: s($0["id"]), accountId: s($0["accountId"]), name: s($0["name"]), role: s($0["role"]), unread: $0["unread"] as? Int ?? 0) }
            settings = (st["settings"] as? [String: String]) ?? [:]
        } catch { say(error) }
    }

    func reload() async {
        let folder = !folderID.isEmpty ? folderID : (folderRole == "snoozed" ? "snoozed" : (folderRole == "starred" ? "" : "role:\(folderRole)"))
        var q: [String: String] = ["account": accountFilter, "limit": "200"]
        if query.isEmpty { q["folder"] = folder; if folderRole == "starred" && folderID.isEmpty { q["q"] = "is:starred" } } else { q["q"] = query }
        if settings["conversations"] == "false" { q["flat"] = "1" }
        do {
            let a = try await core.get("/api/threads", q) as? [[String: Any]] ?? []
            threads = a.map { Thread(id: s($0["id"]), accountId: s($0["accountId"]), subject: s($0["subject"]), snippet: s($0["snippet"]), people: (($0["participants"] as? [String]) ?? []).joined(separator: ", "),
                                     date: date($0["date"]), count: $0["count"] as? Int ?? 1, unread: $0["unread"] as? Int ?? 0, starred: $0["starred"] as? Bool ?? false, attach: $0["hasAttachments"] as? Bool ?? false) }
        } catch { say(error) }
    }

    func messages(_ t: Thread) async -> [Message] {
        do {
            let a = try await core.get("/api/thread", ["id": t.id]) as? [[String: Any]] ?? []
            if t.unread > 0 { await act("read", [t.id]) }
            return a.map { m in
                Message(id: s(m["id"]), accountId: s(m["accountId"]), remoteId: s(m["remoteId"]), subject: s(m["subject"]), fromName: s((m["from"] as? [String: Any])?["name"]), fromEmail: s((m["from"] as? [String: Any])?["email"]),
                        to: (m["to"] as? [[String: Any]] ?? []).map { addr($0) }, date: date(m["date"]), text: s(m["bodyText"]), html: s(m["bodyHtml"]), messageId: s(m["messageId"]),
                        attachments: (m["attachments"] as? [[String: Any]] ?? []).map { Attachment(id: s($0["id"]), filename: s($0["filename"]), type: s($0["contentType"]), size: $0["size"] as? Int ?? 0) })
            }
        } catch { say(error); return [] }
    }

    func act(_ kind: String, _ ids: [String]) async {
        do { try await core.post("/api/act", ["kind": kind, "threadIds": ids, "folderId": "", "accountId": ids.first.map { String($0.split(separator: "/").first ?? "") } ?? ""]); await refresh(); await reload() } catch { say(error) }
    }

    func syncNow() async { do { try await core.post("/api/sync", timeout: 300); await refresh(); await reload() } catch { say(error) } }

    private func poll() async {
        while true {
            do {
                guard let r = try await core.get("/api/events", ["since": String(seq)], timeout: 40) as? [String: Any] else { continue }
                seq = r["seq"] as? Int ?? seq
                let evs = r["events"] as? [[String: Any]] ?? []
                if evs.contains(where: { ["new", "synced", "syncdone", "accounts", "outbox", "sent", "snooze"].contains(s($0["type"])) }) { await refresh(); await reload() }
            } catch { try? await Task.sleep(nanoseconds: 3_000_000_000) }
        }
    }

    func handle(_ url: URL) {
        if url.scheme == "mailto" {
            let to = url.absoluteString.dropFirst("mailto:".count).split(separator: "?").first.map(String.init) ?? ""
            composing = Draft(to: to.removingPercentEncoding ?? to)
        } else if url.pathExtension.lowercased() == "pdf", let d = try? Data(contentsOf: url) {
            pdf = PDFDoc(name: url.lastPathComponent, data: d)
        }
    }

    func send(_ d: Draft) async {
        do {
            let j: [String: Any] = ["accountId": d.accountId, "to": d.to, "cc": d.cc, "subject": d.subject, "bodyText": d.body, "inReplyTo": d.inReplyTo, "references": d.references, "threadHint": d.threadHint]
            _ = try await core.send(j, files: d.files)
            composing = nil
            message = NSLocalizedString("Sent", comment: "")
        } catch { say(error) }
    }
}

struct Draft: Identifiable {
    let id = UUID()
    var accountId = ""; var to = ""; var cc = ""; var subject = ""; var body = ""
    var inReplyTo = ""; var references = ""; var threadHint = ""
    var files: [(name: String, type: String, data: Data)] = []
}

struct PDFDoc: Identifiable { let id = UUID(); var name: String; var data: Data; var space = "" }
