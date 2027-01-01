import Foundation

enum VaultStatus: String, Decodable, Sendable {
    case open, locked, needsPassword, unreadable
}

enum SignIn: String, Codable, Sendable, CaseIterable {
    case password, key, agent
}

enum SessionPhase: String, Decodable, Sendable {
    case connecting, connected, closed, failed
}

enum CursorShape: String, Codable, Sendable, CaseIterable {
    case block, bar, underline
}

struct Host: Decodable, Identifiable, Hashable, Sendable {
    let id: String
    let label: String
    let title: String
    let detail: String
    let address: String
    let port: Int
    let username: String
    let auth: String
    let hasPassword: Bool
    let keyId: String
    let jumpId: String
    let folder: String
    let tags: [String]
    let startupCommand: String
    let os: String
    let lastUsed: Date?
    let team: String
    let readOnly: Bool

    func matches(_ query: String) -> Bool {
        ([title, address, username, folder] + tags).contains { $0.localizedCaseInsensitiveContains(query) }
    }
}

struct SSHKey: Decodable, Identifiable, Hashable, Sendable {
    let id: String
    let label: String
    let type: String
    let `public`: String
    let fingerprint: String
    let hasPassphrase: Bool
    let team: String
    let readOnly: Bool

    var kind: String {
        type.replacingOccurrences(of: "ssh-", with: "").uppercased()
    }
}

struct Team: Decodable, Identifiable, Hashable, Sendable {
    let id: String
    let name: String
    let folder: String
    let about: String
    let access: String
    let editable: Bool

    func holds(_ path: String) -> Bool {
        path == folder || path.hasPrefix(folder + "/")
    }
}

struct Question: Decodable, Hashable, Sendable {
    let title: String
    let message: String
    let action: String
    let danger: Bool
}

struct SavedHost: Decodable, Sendable {
    let id: String
    let question: Question?
}

struct Snippet: Codable, Identifiable, Hashable, Sendable {
    var id: String
    var label: String
    var command: String

    var title: String {
        label.isEmpty ? String(command.prefix { $0 != "\n" }) : label
    }
}

struct Session: Decodable, Identifiable, Hashable, Sendable {
    let id: String
    let hostId: String
    let title: String
    let detail: String
    let state: SessionPhase
    let problem: String?
    let hint: String?
    let step: String?
    let opened: Date
}

struct Preferences: Codable, Equatable, Sendable {
    var fontSize: Double = 13
    var cursorStyle: String = CursorShape.block.rawValue
    var cursorBlink = true
    var hideAddresses = false
    var lockAfterMinutes = 15
}

struct TerminalTheme: Decodable, Identifiable, Hashable, Sendable {
    let name: String
    let label: String
    let dark: Bool
    let background: UInt32
    let foreground: UInt32
    let accent: UInt32
    let ansi: [UInt32]

    var id: String { name }
}

enum SyncStatus: String, Decodable, Sendable {
    case off, needsKey, on
}

struct SyncState: Decodable, Sendable {
    var status = SyncStatus.off
    var name = ""
    var server = ""
    var address = ""
    var running = false
    var ended = false
    var problem: String?
    var lastSync: Date?
    var conflicts: [SyncConflict] = []
}

struct SyncConflict: Decodable, Identifiable, Hashable, Sendable {
    let key: String
    let title: String
    let device: String
    let localDeleted: Bool
    let remoteDeleted: Bool
    let fields: [SyncChange]

    var id: String { key }
}

struct SyncChange: Decodable, Identifiable, Hashable, Sendable {
    let name: String
    let local: String
    let remote: String

    var id: String { name }
}

struct SyncProvider: Codable, Identifiable, Hashable, Sendable {
    let name: String
    let issuer: String
    let clientId: String
    let mode: String?
    let company: String?

    var id: String { clientId }
}

struct SyncServer: Decodable, Sendable {
    let server: String
    let place: String
    let providers: [SyncProvider]
}

struct SignInLink: Codable, Sendable {
    let link: URL
}

struct RemoteVault: Decodable, Sendable {
    let found: Bool
}

struct AppState: Decodable, Sendable {
    let status: VaultStatus
    let problem: String?
    let resettable: Bool
    let hasPassword: Bool
    let version: String
    let hosts: [Host]
    let keys: [SSHKey]
    let snippets: [Snippet]
    let folders: [String]
    let teams: [Team]
    let sessions: [Session]
    let settings: Preferences
    let sync: SyncState
}

struct Prompt: Decodable, Identifiable, Hashable, Sendable {
    enum Kind: String, Decodable, Sendable {
        case hostKey, changedHostKey, password, passphrase
    }

    let id: String
    let kind: Kind
    let subject: String
    let keyType: String?
    let fingerprint: String?
    let oldFingerprint: String?
}

struct CoreEvent: Decodable, Sendable {
    enum Kind: String, Decodable, Sendable {
        case changed, session, output, prompt, notice
    }

    let type: Kind
    let id: String?
    let title: String?
    let message: String?
    let prompt: Prompt?
}

struct Created: Decodable, Sendable {
    let id: String
}

struct PasteQuestion: Decodable, Sendable {
    let lines: Int
    let preview: String
}

struct CopiedText: Decodable, Sendable {
    let text: String
}

struct HostDraft: Encodable, Identifiable, Sendable {
    var id = ""
    var label = ""
    var address = ""
    var port = 22
    var username = ""
    var auth = SignIn.password
    var password: String?
    var keyId = ""
    var jumpId = ""
    var folder = ""
    var startupCommand = ""
    var agreed = false
    private(set) var savedPassword = false

    private enum CodingKeys: String, CodingKey {
        case id, label, address, port, username, auth, password, keyId, jumpId, folder, startupCommand, agreed
    }

    init() {}

    init(_ host: Host) {
        id = host.id
        label = host.label
        address = host.address
        port = host.port
        username = host.username
        auth = SignIn(rawValue: host.auth) ?? .password
        keyId = host.keyId
        jumpId = host.jumpId
        folder = host.folder
        startupCommand = host.startupCommand
        savedPassword = host.hasPassword
    }
}
