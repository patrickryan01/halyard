import SwiftUI
import PDFKit
import PencilKit
import VisionKit
import UniformTypeIdentifiers

struct RootView: View {
    @EnvironmentObject var m: Model
    var body: some View {
        Group {
            if !m.ready { ProgressView() }
            else if m.addingAccount { AddAccountView() }
            else {
                TabView(selection: $m.section) {
                    MailView().tabItem { Label("Mail", systemImage: "envelope") }.tag(Section.mail)
                    FilesView().tabItem { Label("Files", systemImage: "folder") }.tag(Section.files)
                    PDFHome().tabItem { Label("PDF", systemImage: "doc.richtext") }.tag(Section.pdf)
                    ScanView().tabItem { Label("Scan", systemImage: "doc.viewfinder") }.tag(Section.scan)
                    SettingsView().tabItem { Label("Settings", systemImage: "gearshape") }.tag(Section.settings)
                }
            }
        }
        .tint(Color(red: 0.06, green: 0.46, blue: 0.43))
        .sheet(item: $m.composing) { d in ComposeView(draft: d) }
        .fullScreenCover(item: $m.pdf) { d in PDFScreen(doc: d) }
        .alert(m.message ?? "", isPresented: Binding(get: { m.message != nil }, set: { if !$0 { m.message = nil } })) { Button("OK", role: .cancel) {} }
    }
}

struct AddAccountView: View {
    @EnvironmentObject var m: Model
    @State private var email = ""; @State private var password = ""; @State private var found: [String: Any]?
    @State private var imap = ""; @State private var smtp = ""; @State private var user = ""; @State private var busy = false; @State private var error = ""
    var body: some View {
        Form {
            Section { Text("Halyard").font(.largeTitle.bold()); Text("Email that does its job and gets out of the way.").foregroundStyle(.secondary) }
            Section {
                TextField("Email address", text: $email).textInputAutocapitalization(.never).keyboardType(.emailAddress).autocorrectionDisabled()
                if found == nil { Button("Next") { Task { await discover() } }.disabled(!email.contains("@") || busy) }
            }
            if let f = found {
                let kind = f["kind"] as? String ?? "imap"
                Section(f["provider"] as? String ?? "") {
                    if kind == "microsoft" { Button("Sign in with Microsoft") { Task { await microsoft() } }.disabled(busy) }
                    else {
                        if kind == "google" { Text("Gmail signs in with an app password. Turn on 2-Step Verification in your Google account, create an app password, and paste it here.").font(.footnote) }
                        SecureField(kind == "google" ? "App password" : "Password", text: $password)
                        if kind != "google" && kind != "jmap" {
                            TextField("Incoming server", text: $imap).textInputAutocapitalization(.never)
                            TextField("Outgoing server", text: $smtp).textInputAutocapitalization(.never)
                            TextField("User name (if not the address)", text: $user).textInputAutocapitalization(.never)
                        }
                        Button("Add account") { Task { await add(f) } }.disabled(password.isEmpty || busy)
                    }
                }
            }
            if busy { ProgressView() }
            if !error.isEmpty { Text(error).foregroundStyle(.red) }
        }
    }
    func discover() async {
        busy = true; error = ""
        do { let r = try await m.core.post("/api/discover", ["email": email.trimmingCharacters(in: .whitespaces)], timeout: 30); found = r; imap = r["imapHost"] as? String ?? ""; smtp = r["smtpHost"] as? String ?? ""; user = r["username"] as? String ?? "" }
        catch { self.error = error.localizedDescription }
        busy = false
    }
    func add(_ f: [String: Any]) async {
        busy = true; error = ""
        let k = (f["kind"] as? String) == "google" ? "imap" : ((f["kind"] as? String) ?? "imap")
        let b: [String: Any] = ["kind": k, "email": email.trimmingCharacters(in: .whitespaces), "password": password, "username": user, "imapHost": imap, "imapPort": f["imapPort"] as? Int ?? 993,
                                "imapSecurity": f["imapSecurity"] as? String ?? "ssl", "smtpHost": smtp, "smtpPort": f["smtpPort"] as? Int ?? 587, "smtpSecurity": f["smtpSecurity"] as? String ?? "starttls",
                                "pop3Host": f["pop3Host"] as? String ?? "", "pop3Port": f["pop3Port"] as? Int ?? 0, "pop3Security": f["pop3Security"] as? String ?? "", "jmapUrl": f["jmapUrl"] as? String ?? ""]
        do { try await m.core.post("/api/accounts/password", b, timeout: 60); await m.refresh(); m.addingAccount = false; await m.reload() } catch { self.error = error.localizedDescription }
        busy = false
    }
    func microsoft() async {
        busy = true; error = ""
        do {
            let s = try await m.core.post("/api/accounts/oauth/start", ["kind": "microsoft"])
            if let u = URL(string: s["url"] as? String ?? "") { await UIApplication.shared.open(u) }
            while true {
                let r = try await m.core.post("/api/accounts/oauth/wait", [:], query: ["id": s["id"] as? String ?? ""], timeout: 40)
                if r["pending"] as? Bool != true { break }
            }
            await m.refresh(); m.addingAccount = false; await m.reload()
        } catch { self.error = error.localizedDescription }
        busy = false
    }
}

struct MailView: View {
    @EnvironmentObject var m: Model
    @State private var q = ""
    var body: some View {
        NavigationSplitView {
            List {
                Button("All accounts") { m.accountFilter = ""; m.folderID = ""; Task { await m.reload() } }
                ForEach(m.accounts) { a in Button(a.email) { m.accountFilter = a.id; m.folderID = ""; Task { await m.reload() } } }
                Section {
                    ForEach([("inbox", "Inbox"), ("starred", "Starred"), ("snoozed", "Snoozed"), ("sent", "Sent"), ("drafts", "Drafts"), ("archive", "Archive"), ("spam", "Spam"), ("trash", "Trash")], id: \.0) { role, label in
                        Button(LocalizedStringKey(label)) { m.folderRole = role; m.folderID = ""; Task { await m.reload() } }
                    }
                }
                Section { ForEach(m.folders.filter { $0.role.isEmpty || $0.role == "custom" }) { f in Button(f.name) { m.folderID = f.id; Task { await m.reload() } } } }
            }.navigationTitle("Halyard")
        } content: {
            List(m.threads) { t in
                NavigationLink(value: t) {
                    VStack(alignment: .leading) {
                        HStack { Text(t.people).fontWeight(t.unread > 0 ? .bold : .regular).lineLimit(1); Spacer(); Text(t.date, style: .date).font(.caption) }
                        Text(t.subject + (t.count > 1 ? "  (\(t.count))" : "")).lineLimit(1)
                        Text(t.snippet).font(.footnote).foregroundStyle(.secondary).lineLimit(1)
                    }
                }
            }
            .navigationTitle("Inbox")
            .searchable(text: $q).onSubmit(of: .search) { m.query = q; Task { await m.reload() } }
            .refreshable { await m.syncNow() }
            .toolbar { ToolbarItem(placement: .primaryAction) { Button { m.composing = Draft(accountId: m.accountFilter.isEmpty ? (m.accounts.first?.id ?? "") : m.accountFilter) } label: { Image(systemName: "square.and.pencil") } } }
            .navigationDestination(for: Thread.self) { t in ThreadView(thread: t) }
        } detail: { Text("Select a conversation").foregroundStyle(.secondary) }
    }
}

struct ThreadView: View {
    @EnvironmentObject var m: Model
    let thread: Thread
    @State private var msgs: [Message] = []
    var body: some View {
        List(msgs) { msg in
            VStack(alignment: .leading, spacing: 8) {
                Text(msg.fromName.isEmpty ? msg.fromEmail : msg.fromName).bold()
                Text("To: " + msg.to.joined(separator: ", ")).font(.caption).foregroundStyle(.secondary)
                Text(msg.text.isEmpty ? (msg.html.replacingOccurrences(of: "<[^>]+>", with: "", options: .regularExpression)) : msg.text)
                ForEach(msg.attachments.filter { $0.type == "application/pdf" || $0.filename.lowercased().hasSuffix(".pdf") }) { a in
                    Button { Task { if let d = try? await m.core.bytes("/api/attachment", ["account": msg.accountId, "msg": msg.remoteId, "att": a.id, "name": a.filename]) { m.pdf = PDFDoc(name: a.filename, data: d) } } } label: { Label(a.filename, systemImage: "doc.richtext") }
                }
                HStack {
                    Button("Reply") { m.composing = Draft(accountId: msg.accountId, to: msg.fromEmail, subject: msg.subject.lowercased().hasPrefix("re:") ? msg.subject : "Re: " + msg.subject, body: "\n\n> " + msg.text.replacingOccurrences(of: "\n", with: "\n> "), inReplyTo: msg.messageId, references: msg.messageId, threadHint: thread.id) }
                    Button("Forward") { m.composing = Draft(accountId: msg.accountId, subject: "Fwd: " + msg.subject, body: "\n\n---------- Forwarded message ----------\n" + msg.text) }
                }.buttonStyle(.bordered)
            }
        }
        .navigationTitle(thread.subject)
        .toolbar { ToolbarItemGroup { Button { Task { await m.act("archive", [thread.id]) } } label: { Image(systemName: "archivebox") }; Button { Task { await m.act("trash", [thread.id]) } } label: { Image(systemName: "trash") } } }
        .task { msgs = await m.messages(thread) }
    }
}

struct ComposeView: View {
    @EnvironmentObject var m: Model
    @State var draft: Draft
    @State private var picking = false
    init(draft: Draft) { _draft = State(initialValue: draft) }
    var body: some View {
        NavigationStack {
            Form {
                TextField("To", text: $draft.to).textInputAutocapitalization(.never).keyboardType(.emailAddress)
                TextField("Cc", text: $draft.cc).textInputAutocapitalization(.never)
                TextField("Subject", text: $draft.subject)
                ForEach(draft.files.indices, id: \.self) { i in Label(draft.files[i].name, systemImage: "paperclip") }
                TextEditor(text: $draft.body).frame(minHeight: 240)
            }
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Cancel") { m.composing = nil } }
                ToolbarItemGroup(placement: .primaryAction) {
                    Button { picking = true } label: { Image(systemName: "paperclip") }
                    Button("Send") { Task { await m.send(draft) } }.disabled(draft.to.isEmpty)
                }
            }
            .fileImporter(isPresented: $picking, allowedContentTypes: [.item], allowsMultipleSelection: true) { r in
                if case .success(let urls) = r { for u in urls where u.startAccessingSecurityScopedResource() { if let d = try? Data(contentsOf: u) { draft.files.append((u.lastPathComponent, UTType(filenameExtension: u.pathExtension)?.preferredMIMEType ?? "application/octet-stream", d)) }; u.stopAccessingSecurityScopedResource() } }
            }
        }
    }
}

struct PDFHome: View {
    @EnvironmentObject var m: Model
    @State private var picking = false
    var body: some View {
        NavigationStack {
            VStack(spacing: 12) {
                Text("Read, sign and send PDFs, and scan paper into one.").foregroundStyle(.secondary)
                Button { picking = true } label: { Label("Open a PDF", systemImage: "folder").frame(maxWidth: .infinity) }.buttonStyle(.borderedProminent)
                Button { m.section = .files } label: { Label("Open from Files", systemImage: "folder.badge.person.crop").frame(maxWidth: .infinity) }.buttonStyle(.bordered)
                Button { m.section = .scan } label: { Label("Scan a document", systemImage: "doc.viewfinder").frame(maxWidth: .infinity) }.buttonStyle(.bordered)
                Spacer()
            }.padding().navigationTitle("PDF")
            .fileImporter(isPresented: $picking, allowedContentTypes: [.pdf]) { r in if case .success(let u) = r, u.startAccessingSecurityScopedResource() { if let d = try? Data(contentsOf: u) { m.pdf = PDFDoc(name: u.lastPathComponent, data: d) }; u.stopAccessingSecurityScopedResource() } }
        }
    }
}

/// PDFKit shows the pages; the signature is drawn with PencilKit, placed by dragging, and flattened into the page by the shared core.
struct PDFScreen: View {
    @EnvironmentObject var m: Model
    @State var doc: PDFDoc
    @State private var signing = false
    @State private var sig: UIImage?
    @State private var pos = CGSize(width: 0.2, height: 0.6)
    @State private var width: CGFloat = 0.35
    @State private var shown = 0
    var body: some View {
        NavigationStack {
            ZStack {
                PDFKitView(data: doc.data, page: $shown)
                if let s = sig { GeometryReader { g in Image(uiImage: s).resizable().scaledToFit().frame(width: g.size.width * width).border(.teal).position(x: g.size.width * (pos.width + width / 2), y: g.size.height * (pos.height + 0.05)).gesture(DragGesture().onChanged { v in pos = CGSize(width: min(max(0, v.location.x / g.size.width - width / 2), 1 - width), height: min(max(0, v.location.y / g.size.height - 0.05), 0.95)) }) } }
            }
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Back") { m.pdf = nil } }
                ToolbarItemGroup(placement: .primaryAction) {
                    if sig == nil { Button { signing = true } label: { Image(systemName: "signature") } }
                    else { Button("Place") { place() } }
                    ShareLink(item: tmpURL()) { Image(systemName: "square.and.arrow.up") }
                    Button { m.composing = Draft(accountId: m.accounts.first?.id ?? "", files: [(doc.name, "application/pdf", doc.data)]); m.pdf = nil } label: { Image(systemName: "envelope") }
                }
            }
            .sheet(isPresented: $signing) { SignatureSheet { sig = $0 } }
        }
    }
    func tmpURL() -> URL { let u = FileManager.default.temporaryDirectory.appendingPathComponent(doc.name); try? doc.data.write(to: u); return u }
    func place() {
        guard let s = sig, let png = s.pngData(), let pdf = PDFDocument(data: doc.data), let page = pdf.page(at: shown) else { return }
        let b = page.bounds(for: .mediaBox)
        let h = Double(width) * Double(s.size.height / s.size.width) * Double(b.width / b.height)
        do { doc.data = try m.core.signPDF(doc.data, page: shown + 1, png: png, x: Double(pos.width), y: Double(pos.height), w: Double(width), h: h); sig = nil } catch { m.say(error) }
    }
}

struct PDFKitView: UIViewRepresentable {
    let data: Data
    @Binding var page: Int
    func makeUIView(context: Context) -> PDFView { let v = PDFView(); v.autoScales = true; v.displayMode = .singlePageContinuous; v.displayDirection = .vertical; return v }
    func updateUIView(_ v: PDFView, context: Context) { if v.document?.dataRepresentation() != data { v.document = PDFDocument(data: data) } }
}

struct SignatureSheet: View {
    @Environment(\.dismiss) var dismiss
    let done: (UIImage) -> Void
    @State private var canvas = PKCanvasView()
    @State private var typed = ""
    @State private var mode = 0
    var body: some View {
        NavigationStack {
            VStack {
                Picker("", selection: $mode) { Text("Draw").tag(0); Text("Type").tag(1) }.pickerStyle(.segmented)
                if mode == 0 { CanvasView(canvas: $canvas).frame(height: 200).border(.gray) }
                else { TextField("Your name", text: $typed).textFieldStyle(.roundedBorder) }
                Button("Use this signature") {
                    if mode == 0 { let r = canvas.drawing.bounds.insetBy(dx: -8, dy: -8); if !canvas.drawing.bounds.isEmpty { done(canvas.drawing.image(from: r, scale: 3)) } }
                    else if !typed.isEmpty {
                        let a: [NSAttributedString.Key: Any] = [.font: UIFont(name: "SnellRoundhand-Bold", size: 64) ?? UIFont.italicSystemFont(ofSize: 64), .foregroundColor: UIColor.black]
                        let sz = (typed as NSString).size(withAttributes: a)
                        done(UIGraphicsImageRenderer(size: CGSize(width: sz.width + 20, height: sz.height + 10)).image { _ in (typed as NSString).draw(at: CGPoint(x: 10, y: 5), withAttributes: a) })
                    }
                    dismiss()
                }.buttonStyle(.borderedProminent)
                Spacer()
            }.padding().navigationTitle("Sign")
        }
    }
}

struct CanvasView: UIViewRepresentable {
    @Binding var canvas: PKCanvasView
    func makeUIView(context: Context) -> PKCanvasView { canvas.drawingPolicy = .anyInput; canvas.tool = PKInkingTool(.pen, color: .black, width: 4); canvas.backgroundColor = .white; return canvas }
    func updateUIView(_ v: PKCanvasView, context: Context) {}
}

/// VisionKit's own document camera finds the edges, flattens and cleans each page; the shared core writes the PDF.
struct ScanView: View {
    @EnvironmentObject var m: Model
    @State private var showing = false
    var body: some View {
        VStack(spacing: 16) {
            Image(systemName: "doc.viewfinder").font(.system(size: 64)).foregroundStyle(.tint)
            Text("Scan paper into a clean PDF.").foregroundStyle(.secondary)
            Button("Start scanning") { showing = true }.buttonStyle(.borderedProminent).disabled(!VNDocumentCameraViewController.isSupported)
        }
        .sheet(isPresented: $showing) {
            DocumentCamera { pages in
                showing = false
                let jpegs = pages.compactMap { $0.jpegData(compressionQuality: 0.82) }
                if jpegs.isEmpty { return }
                do { let pdf = try m.core.scanToPDF(jpegs); m.pdf = PDFDoc(name: "Scan \(Date().formatted(date: .numeric, time: .shortened)).pdf", data: pdf) } catch { m.say(error) }
            }
        }
    }
}

struct DocumentCamera: UIViewControllerRepresentable {
    let done: ([UIImage]) -> Void
    func makeCoordinator() -> Coordinator { Coordinator(done) }
    func makeUIViewController(context: Context) -> VNDocumentCameraViewController { let v = VNDocumentCameraViewController(); v.delegate = context.coordinator; return v }
    func updateUIViewController(_ v: VNDocumentCameraViewController, context: Context) {}
    final class Coordinator: NSObject, VNDocumentCameraViewControllerDelegate {
        let done: ([UIImage]) -> Void
        init(_ d: @escaping ([UIImage]) -> Void) { done = d }
        func documentCameraViewController(_ c: VNDocumentCameraViewController, didFinishWith scan: VNDocumentCameraScan) { done((0..<scan.pageCount).map { scan.imageOfPage(at: $0) }) }
        func documentCameraViewControllerDidCancel(_ c: VNDocumentCameraViewController) { done([]) }
        func documentCameraViewController(_ c: VNDocumentCameraViewController, didFailWithError error: Error) { done([]) }
    }
}

struct FilesView: View {
    @EnvironmentObject var m: Model
    @State private var url = ""; @State private var token = ""; @State private var spaces: [[String: Any]] = []; @State private var files: [[String: Any]] = []; @State private var space = ""; @State private var error = ""
    var body: some View {
        NavigationStack {
            Group {
                if !m.hearthConnected {
                    Form {
                        Text("Your Hearth files, by department and folder, with who wrote them.")
                        TextField("Hearth address", text: $url).textInputAutocapitalization(.never)
                        SecureField("App password", text: $token)
                        Button("Connect") { Task { do { try await m.core.post("/api/hearth/connect", ["url": url, "token": token]); await status() } catch { self.error = error.localizedDescription } } }
                        if !error.isEmpty { Text(error).foregroundStyle(.red) }
                    }
                } else {
                    List {
                        Picker("Folder", selection: $space) { ForEach(spaces.indices, id: \.self) { i in Text(String(repeating: "  ", count: spaces[i]["depth"] as? Int ?? 0) + (spaces[i]["name"] as? String ?? "")).tag(spaces[i]["id"] as? String ?? "") } }
                        ForEach(files.indices, id: \.self) { i in
                            let f = files[i]
                            Button { Task { if (f["kind"] as? String) == "pdf", let d = try? await m.core.bytes("/api/hearth/file", ["id": f["id"] as? String ?? "", "name": (f["title"] as? String ?? "") + ".pdf"]) { m.pdf = PDFDoc(name: (f["title"] as? String ?? "") + ".pdf", data: d, space: space) } } } label: {
                                VStack(alignment: .leading) { Text(f["title"] as? String ?? ""); Text(f["author"] as? String ?? "").font(.caption).foregroundStyle(.secondary) }
                            }
                        }
                    }
                    .onChange(of: space) { _ in Task { files = (try? await m.core.get("/api/hearth/files", ["space": space]) as? [[String: Any]]) ?? [] } }
                }
            }.navigationTitle("Files").task { await status() }
        }
    }
    func status() async {
        let st = try? await m.core.get("/api/hearth/status") as? [String: Any]
        m.hearthConnected = (st?["connected"] as? Bool) == true
        if m.hearthConnected { spaces = (try? await m.core.get("/api/hearth/tree") as? [[String: Any]]) ?? []; if space.isEmpty { space = spaces.first?["id"] as? String ?? "" } }
    }
}

struct SettingsView: View {
    @EnvironmentObject var m: Model
    var body: some View {
        NavigationStack {
            List {
                Section("Accounts") {
                    ForEach(m.accounts) { a in Text(a.email).swipeActions { Button("Remove", role: .destructive) { Task { try? await m.core.post("/api/accounts/remove", ["id": a.id]); await m.refresh(); await m.reload() } } } }
                    Button("Add account") { m.addingAccount = true }
                }
                Section("Mail") {
                    Toggle("Notifications", isOn: bind("notifications", def: true))
                    Toggle("Conversations", isOn: bind("conversations", def: true))
                    Toggle("Load images in messages", isOn: bind("loadImages", def: false))
                }
            }.navigationTitle("Settings")
        }
    }
    func bind(_ k: String, def: Bool) -> Binding<Bool> {
        Binding(get: { (m.settings[k] ?? (def ? "true" : "false")) == "true" }, set: { v in Task { try? await m.core.post("/api/settings", [k: v ? "true" : "false"]); await m.refresh() } })
    }
}
