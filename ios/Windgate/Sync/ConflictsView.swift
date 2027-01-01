import SwiftUI

struct ConflictsView: View {
    let conflicts: [SyncConflict]

    @Environment(AppStore.self) private var store
    @Environment(\.dismiss) private var dismiss
    @State private var index = 0
    @State private var choices: [String: Bool] = [:]
    @State private var problem: String?
    @State private var working = false

    private var current: SyncConflict { conflicts[min(index, conflicts.count - 1)] }

    private var heading: String {
        guard conflicts.count > 1 else { return current.title }
        return "\(current.title) · \(min(index + 1, conflicts.count)) of \(conflicts.count)"
    }

    var body: some View {
        List {
            Group {
                Text(heading)
                    .font(.headline)

                side("This iPhone", deleted: current.localDeleted, value: \.local)
                Button("Keep This Version") { choose(remote: false) }
                    .disabled(working)

                side(current.device, deleted: current.remoteDeleted, value: \.remote)
                Button("Use This Version") { choose(remote: true) }
                    .disabled(working)

                if let problem {
                    ListNote(text: problem, failed: true)
                }
            }
            .listRowSeparator(.hidden)
        }
        .listStyle(.plain)
        .navigationTitle("Choose a Version")
        .navigationBarTitleDisplayMode(.inline)
    }

    @ViewBuilder
    private func side(_ name: String, deleted: Bool, value: KeyPath<SyncChange, String>) -> some View {
        ListTitle("\(name)")

        if deleted {
            Text("Deleted")
                .foregroundStyle(.secondary)
        } else {
            ForEach(current.fields) { field in
                LabeledContent(field.name, value: shown(field[keyPath: value]))
            }
        }
    }

    private func shown(_ value: String) -> String {
        value.isEmpty ? "—" : value
    }

    private func choose(remote: Bool) {
        choices[current.key] = remote
        index = min(index + 1, conflicts.count)

        guard index == conflicts.count else { return }
        working = true
        problem = nil

        Task {
            defer { working = false }

            do {
                try await store.resolve(choices)
                dismiss()
            } catch {
                problem = error.localizedDescription
            }
        }
    }
}
