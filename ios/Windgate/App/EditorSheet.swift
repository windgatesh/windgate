import SwiftUI

struct EditorSheet<Content: View>: View {
    private let title: String
    private let blocked: Bool
    private let save: () -> Void
    private let content: Content

    @Environment(\.dismiss) private var dismiss
    @State private var fields: CGFloat = 320
    @State private var footer: CGFloat = 74

    init(_ title: String, blocked: Bool = false, save: @escaping () -> Void, @ViewBuilder content: () -> Content) {
        self.title = title
        self.blocked = blocked
        self.save = save
        self.content = content()
    }

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 10) { content }
                    .padding(.horizontal, 20)
                    .padding(.vertical, 8)
            }
            .safeAreaInset(edge: .bottom, spacing: 0) {
                WideButton("Save", action: save)
                    .disabled(blocked)
                    .padding(.horizontal, 20)
                    .padding(.vertical, 12)
                    .onGeometryChange(for: CGFloat.self) { $0.size.height } action: { footer = $0 }
            }
            .scrollBounceBehavior(.basedOnSize)
            .scrollDismissesKeyboard(.immediately)
            .onScrollGeometryChange(for: CGFloat.self) { scroll in
                scroll.contentSize.height + scroll.contentInsets.top
            } action: { _, needed in
                fields = needed
            }
            .navigationTitle(title)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button(role: .close) { dismiss() }
                }
            }
        }
        .presentationDetents([.height(fields + footer)])
        .presentationBackground(Color(uiColor: .systemBackground))
    }
}

struct WideButton: View {
    private let title: LocalizedStringKey
    private let action: () -> Void

    init(_ title: LocalizedStringKey, action: @escaping () -> Void) {
        self.title = title
        self.action = action
    }

    var body: some View {
        Button(action: action) {
            Text(title)
                .fontWeight(.semibold)
                .frame(maxWidth: .infinity)
        }
        .controlSize(.extraLarge)
        .mainAction()
    }
}

private struct FieldBox: ViewModifier {
    func body(content: Content) -> some View {
        content
            .padding(.horizontal, 16)
            .padding(.vertical, 14)
            .frame(maxWidth: .infinity, minHeight: 52)
            .background(.fill.tertiary, in: .rect(cornerRadius: 16))
    }
}

private struct ChoiceBox: ViewModifier {
    func body(content: Content) -> some View {
        content
            .padding(.leading, 16)
            .padding(.trailing, 4)
            .frame(maxWidth: .infinity, minHeight: 52)
            .background(.fill.tertiary, in: .rect(cornerRadius: 16))
    }
}

private struct EntryBox: ViewModifier {
    @FocusState private var focused: Bool

    func body(content: Content) -> some View {
        content
            .focused($focused)
            .modifier(FieldBox())
            .contentShape(.rect)
            .onTapGesture { focused = true }
    }
}

extension View {
    func fieldBox() -> some View {
        modifier(FieldBox())
    }

    func choiceBox() -> some View {
        modifier(ChoiceBox())
    }

    func entryBox() -> some View {
        modifier(EntryBox())
    }

    func plainTyping() -> some View {
        textInputAutocapitalization(.never)
            .autocorrectionDisabled()
    }
}
