import AuthenticationServices
import SwiftUI

struct SyncView: View {
    private static let scheme = "com.windgatesh.windgate"

    @Environment(AppStore.self) private var store
    @Environment(\.webAuthenticationSession) private var browser
    @State private var address = ""
    @State private var server: SyncServer?
    @State private var problem: String?
    @State private var working = false
    @State private var signingOut = false

    var body: some View {
        List {
            Group {
                switch store.sync.status {
                case .off: signedOut
                case .needsKey: SyncKeyForm()
                case .on: synced
                }

                if store.sync.status != .off {
                    Button("Sign Out", role: .destructive) { signingOut = true }
                        .disabled(working)
                }
            }
            .listRowSeparator(.hidden)
        }
        .listStyle(.plain)
        .navigationTitle("Sync")
        .navigationBarTitleDisplayMode(.inline)
        .confirmationDialog("Sign out?", isPresented: $signingOut, titleVisibility: .visible) {
            Button("Sign Out", role: .destructive, action: signOut)
        } message: {
            Text(store.teams.isEmpty ? "Your hosts stay on this iPhone and stop syncing." : "Your own hosts stay on this iPhone. Your teams' don't.")
        }
    }

    @ViewBuilder
    private var signedOut: some View {
        ListTitle("Your Server")
        TextField("sync.example.com", text: $address)
            .keyboardType(.URL)
            .textContentType(.URL)
            .plainTyping()
            .submitLabel(.continue)
            .onSubmit(find)
            .onChange(of: address) { server = nil }
            .entryBox()

        if let server {
            ForEach(server.providers) { provider in
                WideButton("Sign In with \(provider.name)") {
                    enter { try await store.beginSignIn(server.server, provider) }
                }
                .disabled(working)
            }
        } else {
            WideButton("Continue", action: find)
                .disabled(working || address.isEmpty)
        }

        ListNote(text: problem ?? server?.place ?? "Keep your hosts, keys and snippets on every device. End-to-end encrypted: only you can read them.", failed: problem != nil)
    }

    @ViewBuilder
    private var synced: some View {
        SyncAccount()

        if let first = store.sync.conflicts.first {
            NavigationLink {
                ConflictsView(conflicts: store.sync.conflicts)
            } label: {
                VStack(alignment: .leading, spacing: 3) {
                    Text("Needs Your Review")
                        .font(.headline)
                    Text(store.sync.conflicts.count == 1 ? "1 item changed · \(first.device)" : "\(store.sync.conflicts.count) items changed · \(first.device)")
                        .font(.footnote)
                        .foregroundStyle(.secondary)
                }
            }
        }

        LabeledContent("Last Sync") {
            if store.sync.running {
                Text("Syncing…")
            } else if let last = store.sync.lastSync {
                Text(last, format: .relative(presentation: .named))
            } else {
                Text("Not Yet")
            }
        }

        if store.sync.ended {
            Button("Sign In Again") { enter { try await store.beginSignInAgain() } }
                .disabled(working)
        } else {
            Button("Sync Now") { run { try await store.syncNow() } }
                .disabled(working || store.sync.running)
        }

        if let text = problem ?? store.sync.problem {
            ListNote(text: text, failed: true)
        }

        if !store.teams.isEmpty {
            ListTitle("Teams")

            ForEach(store.teams) { team in
                LabeledContent {
                    Text(team.access)
                } label: {
                    Text(team.name)
                    Text(team.about)
                }
            }
        }
    }

    private func find() {
        run { server = try await store.findServer(address) }
    }

    private func signOut() {
        address = store.sync.address
        server = nil
        run { try await store.signOut() }
    }

    private func enter(_ begin: @escaping @MainActor () async throws -> URL) {
        run {
            let link = try await begin()

            do {
                let answer = try await browser.authenticate(using: link, callback: .customScheme(Self.scheme), additionalHeaderFields: [:])
                try await store.finishSignIn(answer)
            } catch {
                store.cancelSignIn()
                guard (error as? ASWebAuthenticationSessionError)?.code == .canceledLogin else { throw error }
            }
        }
    }

    private func run(_ action: @escaping @MainActor () async throws -> Void) {
        guard !working else { return }
        working = true
        problem = nil

        Task {
            defer { working = false }

            do {
                try await action()
            } catch {
                problem = error.localizedDescription
            }
        }
    }
}

private struct SyncAccount: View {
    @Environment(AppStore.self) private var store

    var body: some View {
        VStack(alignment: .leading, spacing: 3) {
            Text(store.sync.name)
                .font(.headline)
            Text(store.sync.server)
                .font(.footnote)
                .foregroundStyle(.secondary)
        }
    }
}

private struct SyncKeyForm: View {
    private enum Vault {
        case unknown, missing, found
    }

    @Environment(AppStore.self) private var store
    @State private var vault = Vault.unknown
    @State private var key = ""
    @State private var repeated = ""
    @State private var problem: String?
    @State private var working = false

    var body: some View {
        Group {
            SyncAccount()
                .task { await check() }

            switch vault {
            case .unknown:
                if problem == nil {
                    Text("Checking your account…")
                        .foregroundStyle(.secondary)
                } else {
                    Button("Try Again") { Task { await check() } }
                }
            case .found:
                ListTitle("Encryption Key")
                SecureField("From your other device", text: $key)
                    .entryBox()
                WideButton("Unlock and Sync", action: turnOn)
                    .disabled(working || key.isEmpty)
            case .missing:
                ListTitle("Encryption Key")
                SecureField("At least 10 characters", text: $key)
                    .entryBox()
                SecureField("Repeat It", text: $repeated)
                    .entryBox()
                WideButton("Turn On Sync", action: turnOn)
                    .disabled(working || key.isEmpty)
            }

            if let problem {
                ListNote(text: problem, failed: true)
            } else if vault == .missing {
                ListNote(text: "Pick a key only you know. You enter it once on each device, and Windgate can't recover it.")
            }
        }
    }

    private func check() async {
        problem = nil

        do {
            vault = try await store.hasRemoteVault() ? .found : .missing
        } catch {
            problem = error.localizedDescription
        }
    }

    private func turnOn() {
        working = true
        problem = nil

        Task {
            defer { working = false }

            do {
                try await store.turnOnSync(key: key, repeated: repeated)
            } catch {
                problem = error.localizedDescription
            }
        }
    }
}
