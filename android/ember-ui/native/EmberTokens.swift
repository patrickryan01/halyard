// GENERATED from tokens.src.json. Do not edit.
import SwiftUI

extension Color {
    init(light: UInt32, dark: UInt32) {
        #if canImport(UIKit)
        self.init(UIColor { $0.userInterfaceStyle == .dark ? UIColor(argb: dark) : UIColor(argb: light) })
        #else
        self.init(NSColor(name: nil) { $0.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua ? NSColor(argb: dark) : NSColor(argb: light) })
        #endif
    }
}
#if canImport(UIKit)
private extension UIColor { convenience init(argb: UInt32) { self.init(red: CGFloat((argb >> 16) & 255) / 255, green: CGFloat((argb >> 8) & 255) / 255, blue: CGFloat(argb & 255) / 255, alpha: CGFloat((argb >> 24) & 255) / 255) } }
#else
private extension NSColor { convenience init(argb: UInt32) { self.init(srgbRed: CGFloat((argb >> 16) & 255) / 255, green: CGFloat((argb >> 8) & 255) / 255, blue: CGFloat(argb & 255) / 255, alpha: CGFloat((argb >> 24) & 255) / 255) } }
#endif

enum EmberTokens {
    static let ember = Color(light: 0xFFD92D20, dark: 0xFFF04438)
    static let emberInk = Color(light: 0xFFB42318, dark: 0xFFFDA29B)
    static let emberDeep = Color(light: 0xFF912018, dark: 0xFFFECDCA)
    static let emberTint = Color(light: 0xFFFEF3F2, dark: 0xFF2A1512)
    static let emberLine = Color(light: 0x47D92D20, dark: 0x66F04438)
    static let onEmber = Color(light: 0xFFFFFFFF, dark: 0xFF0B0E14)
    static let teal = Color(light: 0xFF0B1E2D, dark: 0xFFE7ECF3)
    static let teal600 = Color(light: 0xFF0E7490, dark: 0xFF2BB0D0)
    static let tealTint = Color(light: 0xFFECFEFF, dark: 0xFF0B2530)
    static let bg = Color(light: 0xFFFFFFFF, dark: 0xFF121722)
    static let surface = Color(light: 0xFFF7F8FA, dark: 0xFF0B0E14)
    static let card = Color(light: 0xFFFFFFFF, dark: 0xFF121722)
    static let rail = Color(light: 0xFFFFFFFF, dark: 0xFF0E1219)
    static let raise = Color(light: 0xFFF2F4F7, dark: 0xFF182030)
    static let hover = Color(light: 0xFFF2F4F7, dark: 0xFF1A2232)
    static let ink = Color(light: 0xFF101828, dark: 0xFFE7ECF3)
    static let inkSoft = Color(light: 0xFF475467, dark: 0xFFAEB7C6)
    static let inkFaint = Color(light: 0xFF667085, dark: 0xFF8A93A4)
    static let border = Color(light: 0xFFEAECF0, dark: 0xFF232B39)
    static let line = Color(light: 0xFFD0D5DD, dark: 0xFF3A4556)
    static let lineStrong = Color(light: 0xFF98A2B3, dark: 0xFF6B7689)
    static let focus = Color(light: 0xFFB42318, dark: 0xFFFDA29B)
    static let d1 = Color(light: 0xFFD92D20, dark: 0xFFF04438)
    static let d2 = Color(light: 0xFF0E7490, dark: 0xFF2BB0D0)
    static let d3 = Color(light: 0xFFD97706, dark: 0xFFF5A623)
    static let d4 = Color(light: 0xFF2563EB, dark: 0xFF5B9BFF)
    static let d5 = Color(light: 0xFF7A5AF8, dark: 0xFFA48AFB)
    static let d6 = Color(light: 0xFF039855, dark: 0xFF32D583)
    static let ok = Color(light: 0xFF039855, dark: 0xFF12B76A)
    static let okText = Color(light: 0xFF05603A, dark: 0xFF6CE9A6)
    static let okTint = Color(light: 0xFFECFDF3, dark: 0xFF0B2A1E)
    static let warn = Color(light: 0xFFF79009, dark: 0xFFF79009)
    static let warnText = Color(light: 0xFF93370D, dark: 0xFFFEC84B)
    static let warnTint = Color(light: 0xFFFFFAEB, dark: 0xFF2B1D08)
    static let info = Color(light: 0xFF2E90FA, dark: 0xFF2E90FA)
    static let infoText = Color(light: 0xFF175CD3, dark: 0xFF84CAFF)
    static let infoTint = Color(light: 0xFFEFF8FF, dark: 0xFF0B2236)
    static let crit = Color(light: 0xFFD92D20, dark: 0xFFF04438)
    static let critText = Color(light: 0xFF912018, dark: 0xFFFDA29B)
    static let critTint = Color(light: 0xFFFEF3F2, dark: 0xFF2A1512)
    static let scrim = Color(light: 0x73101828, dark: 0x99000000)
    static let s1: CGFloat = 4, s2: CGFloat = 8, s3: CGFloat = 12, s4: CGFloat = 16, s5: CGFloat = 24, s6: CGFloat = 32
    static let rSm: CGFloat = 8, rMd: CGFloat = 10, rCard: CGFloat = 16
}
