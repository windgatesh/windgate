import SwiftUI

private enum KeySheet: String, Identifiable {
    case generate, load

    var id: String { rawValue }
}

struct KeysView: View {
    @Environment(AppStore.self) private var store
    @State private var sheet: KeySheet?

    var body: some View {
        NavigationStack {
            List(store.keys) { key in
                NavigationLink(value: key) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(key.label)
                            .font(.headline)
                        Text("\(key.kind) · \(key.fingerprint)")
                            .font(.footnote.monospaced())
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                            .truncationMode(.middle)
                    }
                }
                .listRowSeparator(.hidden)
            }
            .listStyle(.plain)
            .overlay {
                if store.keys.isEmpty { empty }
            }
            .navigationTitle("Keys")
            .navigationDestination(for: SSHKey.self) { key in
                KeyDetail(key: key)
            }
            .toolbar {
                ToolbarItem(placement: .topBarPinnedTrailing) {
                    Menu("Add Key", systemImage: "plus") {
                        Button("Generate a New Key", systemImage: "key") { sheet = .generate }
                        Button("Import a Private Key", systemImage: "square.and.arrow.down") { sheet = .load }
                    }
                }
            }
            .sheet(item: $sheet) { sheet in
                KeyEditor(imports: sheet == .load)
            }
        }
    }

    private var empty: some View {
        ContentUnavailableView {
            Label("No SSH Keys", systemImage: "key")
        } description: {
            Text("Sign in without typing a password. Generate a key here and add its public half to the server, or import one you already use.")
        } actions: {
            Button("Generate a Key") { sheet = .generate }
                .mainAction()
        }
    }
}

struct KeyDetail: View {
    let key: SSHKey

    @Environment(AppStore.self) private var store
    @Environment(\.dismiss) private var dismiss
    @State private var deleting = false
    @State private var copies = 0

    var body: some View {
        List {
            Group {
                LabeledContent("Type", value: key.kind)

                if !key.team.isEmpty {
                    LabeledContent("Team", value: key.team)
                }

                LabeledContent("Passphrase", value: key.hasPassphrase ? "Yes" : "No")
                VStack(alignment: .leading, spacing: 4) {
                    Text("Fingerprint")
                    Text(key.fingerprint)
                        .font(.footnote.monospaced())
                        .foregroundStyle(.secondary)
                        .textSelection(.enabled)
                }

                ListTitle("Public Key")
                ListNote(text: "Add it to ~/.ssh/authorized_keys on your servers.")
                Text(key.public)
                    .font(.footnote.monospaced())
                    .textSelection(.enabled)
                Button("Copy Public Key", systemImage: "doc.on.doc") {
                    UIPasteboard.general.string = key.public
                    copies += 1
                }
                ShareLink("Share Public Key", item: key.public)

                if !key.readOnly {
                    Button("Delete Key", systemImage: "trash", role: .destructive) { deleting = true }
                }
            }
            .listRowSeparator(.hidden)
        }
        .listStyle(.plain)
        .navigationTitle(key.label)
        .navigationBarTitleDisplayMode(.inline)
        .sensoryFeedback(.success, trigger: copies)
        .confirmationDialog("Delete \(key.label)?", isPresented: $deleting, titleVisibility: .visible) {
            Button("Delete Key", role: .destructive) {
                store.delete(key)
                dismiss()
            }
        } message: {
            Text(key.team.isEmpty ? "Hosts that sign in with it stop working until you choose another key." : "It will be removed for everyone in \(key.team).")
        }
    }
}

struct KeyEditor: View {
    let imports: Bool

    @Environment(AppStore.self) private var store
    @Environment(\.dismiss) private var dismiss
    @State private var label = ""
    @State private var text = ""
    @State private var passphrase = ""
    @State private var problem: String?
    @State private var working = false

    var body: some View {
        EditorSheet(imports ? "Import Key" : "New Key", blocked: working || (imports && text.isEmpty), save: save) {
            TextField(imports ? "Work laptop key" : "iPhone key", text: $label)
                .fontWeight(.semibold)
                .accessibilityLabel("Name")
                .entryBox()

            if imports {
                TextEditor(text: $text)
                    .font(.footnote.monospaced())
                    .scrollContentBackground(.hidden)
                    .frame(height: 120)
                    .overlay(alignment: .topLeading) {
                        if text.isEmpty {
                            Text("Private key")
                                .foregroundStyle(.tertiary)
                                .padding(.vertical, 8)
                                .allowsHitTesting(false)
                                .accessibilityHidden(true)
                        }
                    }
                    .accessibilityLabel("Private Key")
                    .plainTyping()
                    .privacySensitive()
                    .entryBox()
                PasteButton(payloadType: String.self) { text = $0.first ?? "" }
            }

            SecureField("Passphrase", text: $passphrase)
                .entryBox()
            ListNote(text: problem ?? hint, failed: problem != nil)
                .padding(.horizontal, 4)
        }
    }

    private var hint: String {
        imports
            ? "Only needed if the key has one."
            : "Optional. Windgate creates an Ed25519 key, and a passphrase keeps it protected if you export it."
    }

    private func save() {
        working = true

        Task {
            defer { working = false }

            do {
                if imports {
                    try await store.importKey(label: label, text: text, passphrase: passphrase)
                } else {
                    try await store.generateKey(label: label, passphrase: passphrase)
                }
                dismiss()
            } catch {
                problem = error.localizedDescription
            }
        }
    }
}
