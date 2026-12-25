import SwiftUI

/// One place in a long list: a letter, year, rating or month, how many titles
/// it has, and how many titles come before it.
struct ListMark: Codable, Hashable { var label: String; var count, at: Int }

/// The strip beside a long list: click or drag to jump. Marks with nothing are
/// dim, the current one stands out, and a large letter shows while dragging.
struct MarkStrip: View {
    let marks: [ListMark]
    let current: Int   // the place in the whole list of the first title in view
    @Binding var big: String?
    let jump: (ListMark) -> Void
    @State private var over: Int?
    private var now: Int? { marks.lastIndex { $0.count > 0 && $0.at <= current } }
    private var wide: Bool { marks.contains { $0.label.count > 2 } }
    var body: some View {
        GeometryReader { g in
            let row = min(24, max(1, g.size.height / CGFloat(max(1, marks.count)))), every = max(1, Int((13 / row).rounded(.up)))
            VStack(spacing: 0) {
                ForEach(marks.indices, id: \.self) { i in
                    let m = marks[i], here = i == (over ?? now)
                    // With more marks than fit, only every second or third is written; all can be dragged to.
                    Text(here || (i % every == 0 && !(now.map { abs($0 - i) < every && $0 != i } ?? false)) ? m.label : " ")
                        .font(.system(size: 11, weight: here ? .bold : .medium)).lineLimit(1).fixedSize()
                        .foregroundStyle(here ? AnyShapeStyle(.tint) : AnyShapeStyle(.primary)).opacity(m.count == 0 ? 0.3 : 1)
                        .frame(maxWidth: .infinity).frame(height: row)
                }
            }
            .contentShape(.rect)
            .gesture(DragGesture(minimumDistance: 0).onChanged { v in
                let i = min(marks.count - 1, max(0, Int(v.location.y / row)))
                if i != over { over = i; big = marks[i].label }
            }.onEnded { _ in if let i = over, marks.indices.contains(i) { jump(marks[i]) }; over = nil; big = nil })
        }
        .frame(width: wide ? 66 : 26).padding(.vertical, 6)
        // VoiceOver steps through the marks that have titles.
        .accessibilityElement(children: .ignore).accessibilityLabel("Jump to a place in the list")
        .accessibilityValue(now.map { "\(marks[$0].label), \(count(marks[$0].count, "title"))" } ?? "")
        .accessibilityAdjustableAction { way in
            let l = marks.filter { $0.count > 0 }
            guard let i = l.lastIndex(where: { $0.at <= current }) else { return }
            let j = way == .increment ? i + 1 : i - 1
            if l.indices.contains(j) { jump(l[j]) }
        }
    }
}

/// The large letter in the middle of the list while the strip is dragged.
struct BigMark: View {
    let label: String?
    var body: some View {
        if let label {
            Text(label).font(.system(size: label.count > 2 ? 36 : 76, weight: .heavy)).padding(.horizontal, 26).frame(minWidth: 130, minHeight: 130)
                .background(.regularMaterial, in: .rect(cornerRadius: 26)).allowsHitTesting(false).accessibilityHidden(true)
        }
    }
}
