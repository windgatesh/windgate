import SwiftUI

struct HostEditor: View {
    private static let defaultPort = 22

    @Environment(AppStore.self) private var store
    @Environment(\.dismiss) private var dismiss
    @State private var draft: HostDraft
    @State private var port: String
    @State private var password = ""
    @State private var clearsPassword = false
    @State private var problem: String?
    @State private var showsOptions: Bool
    private let hasPassword: Bool

    init(draft: HostDraft) {
        _draft = State(initialValue: draft)
        _port = State(initialValue: draft.port == Self.defaultPort ? "" : String(draft.port))
        _showsOptions = State(initialValue: !(draft.folder + draft.startupCommand + draft.jumpId).isEmpty)
        hasPassword = draft.savedPassword
    }

    var body: some View {
        EditorSheet(draft.id.isEmpty ? "New Host" : "Edit Host", blocked: draft.address.isEmpty, save: save) {
            connection
            signIn
            options
        }
        .alert("Couldn't Save the Host", isPresented: failing) {
            Button("OK") {}
        } message: {
            Text(problem ?? "")
        }
    }

    @ViewBuilder
    private var connection: some View {
        TextField("Name (optional)", text: $draft.label)
            .fontWeight(.semibold)
            .autocorrectionDisabled()
            .entryBox()
        TextField("server.example.com", text: $draft.address)
            .keyboardType(.URL)
            .textContentType(.URL)
            .plainTyping()
            .accessibilityLabel("Address")
            .entryBox()
        HStack(spacing: 10) {
            TextField("Username", text: $draft.username)
                .textContentType(.username)
                .plainTyping()
                .entryBox()
            TextField(String(Self.defaultPort), text: $port)
                .keyboardType(.numberPad)
                .accessibilityLabel("Port")
                .entryBox()
                .frame(width: 96)
        }
    }

    @ViewBuilder
    private var signIn: some View {
        Picker("Method", selection: $draft.auth) {
            Text("Password").tag(SignIn.password)
            Text("SSH Key").tag(SignIn.key)

            if draft.auth == .agent {
                Text("SSH Agent").tag(SignIn.agent)
            }
        }
        .pickerStyle(.segmented)
        .controlSize(.large)
        .padding(.top, 6)

        if draft.auth == .password {
            SecureField(hasPassword && !clearsPassword ? "Saved, type to replace it" : "Password, or ask each time", text: $password)
                .textContentType(.password)
                .entryBox()

            if hasPassword {
                Toggle("Forget the Saved Password", isOn: $clearsPassword)
                    .tint(.green)
                    .padding(.horizontal, 16)
            }
        }

        if draft.auth == .key {
            LabeledContent("Key") {
                Picker("Key", selection: $draft.keyId) {
                    Text("Choose").tag("")
                    ForEach(store.keys) { key in
                        Text(key.label).tag(key.id)
                    }
                }
                .labelsHidden()
            }
            .choiceBox()
        }
    }

    private var options: some View {
        DisclosureGroup("More Options", isExpanded: $showsOptions) {
            VStack(spacing: 10) {
                TextField("Folder", text: $draft.folder)
                    .autocorrectionDisabled()
                    .entryBox()
                TextField("Command on connect", text: $draft.startupCommand)
                    .font(.body.monospaced())
                    .plainTyping()
                    .entryBox()
                LabeledContent("Jump Host") {
                    Picker("Jump Host", selection: $draft.jumpId) {
                        Text("None").tag("")
                        ForEach(store.hosts.filter { $0.id != draft.id }) { host in
                            Text(host.title).tag(host.id)
                        }
                    }
                    .labelsHidden()
                }
                .choiceBox()
            }
            .padding(.top, 10)
        }
        .foregroundStyle(.primary)
        .tint(.secondary)
        .padding(.horizontal, 4)
        .padding(.vertical, 6)
    }

    private var failing: Binding<Bool> {
        Binding(get: { problem != nil }, set: { shown in
            if !shown { problem = nil }
        })
    }

    private func save() {
        var host = draft
        host.port = port.isEmpty ? Self.defaultPort : Int(port) ?? -1

        if !password.isEmpty {
            host.password = password
        }

        if password.isEmpty, clearsPassword {
            host.password = ""
        }

        do {
            try store.save(host)
            dismiss()
        } catch {
            problem = error.localizedDescription
        }
    }
}
