// Spark AI notifications, from a tiny app with Spark's own name and icon
// (osascript notifications show the Script Editor icon).
//   Spark AI Notify.app/Contents/MacOS/SparkNotify "Title" "Text"
import Foundation
import UserNotifications

@main
struct SparkNotify {
    static func main() async {
        let args = CommandLine.arguments
        let title = args.count > 1 ? args[1] : "Spark AI"
        let body = args.count > 2 ? args[2] : ""
        let center = UNUserNotificationCenter.current()
        guard (try? await center.requestAuthorization(options: [.alert, .sound])) == true else { exit(1) }
        let content = UNMutableNotificationContent()
        content.title = title
        content.body = body
        content.sound = UNNotificationSound(named: UNNotificationSoundName("Glass"))
        try? await center.add(UNNotificationRequest(identifier: UUID().uuidString, content: content, trigger: nil))
        try? await Task.sleep(nanoseconds: 500_000_000)
        exit(0)
    }
}
