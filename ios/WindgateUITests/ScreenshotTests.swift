import XCTest

@MainActor
final class ScreenshotTests: XCTestCase {
    private let app = XCUIApplication()

    override func setUp() async throws {
        continueAfterFailure = true
        executionTimeAllowance = 900
    }

    func testTour() throws {
        app.launch()

        XCTAssertTrue(tab("Hosts").waitForExistence(timeout: 30))
        capture("01-hosts-empty")

        addHost(name: "Production", folder: "Work")
        addHost(name: "Raspberry Pi", folder: "Home")
        capture("03-hosts")

        connect(to: "Production")

        app.terminate()
        app.launch()
        addKey()
        browseSettings()
        saveSnippet()
        search()

        app.terminate()
        app.launch()
        failToConnect()
        fillTheList()
        lock()
    }

    func testSync() throws {
        let password = "correct horse battery"

        app.launch()
        press(tab("Settings"))
        press(app.staticTexts["Sync"])
        sleep(2)
        capture("29-sync")
        fill(app.textFields["sync.example.com"], "http://localhost:8090")
        press(app.buttons["Continue"])
        XCTAssertTrue(app.buttons["Sign In with Windgate account"].waitForExistence(timeout: 20), app.debugDescription)
        capture("30-sync-server")
        press(app.buttons["Sign In with Windgate account"])
        press(XCUIApplication(bundleIdentifier: "com.apple.springboard").buttons["Continue"])

        let page = app.webViews.firstMatch
        XCTAssertTrue(page.textFields.firstMatch.waitForExistence(timeout: 30), app.debugDescription)
        capture("31-sync-sign-in")
        fill(page.textFields.firstMatch, ProcessInfo.processInfo.environment["APPEARANCE"] ?? "light")
        press(app.buttons["Next"])
        fill(page.secureTextFields.firstMatch, password)
        press(page.buttons["Sign in"])

        fill(app.secureTextFields["At least 10 characters"], password)
        fill(app.secureTextFields["Repeat It"], password)
        capture("32-sync-key")
        press(app.buttons["Turn On Sync"])
        XCTAssertTrue(app.buttons["Sync Now"].waitForExistence(timeout: 30), app.debugDescription)
        capture("33-sync-on")
    }

    private func saveSnippet() {
        press(app.staticTexts["Snippets"])
        press(app.buttons["Add Snippet"])
        fill(app.textFields["Name (optional)"], "Restart nginx")
        let command = app.descendants(matching: .any).matching(NSPredicate(format: "placeholderValue == 'sudo systemctl status nginx'"))
        fill(command.firstMatch, "sudo systemctl restart nginx")
        capture("18-new-snippet")
        press(app.buttons["Save"])
        sleep(1)
        capture("19-snippets")
        press(app.navigationBars.buttons.firstMatch)
    }

    private func failToConnect() {
        addHost(name: "Old server", folder: "Home", port: "1")
        press(app.staticTexts["Old server"])
        XCTAssertTrue(app.buttons["Try Again"].waitForExistence(timeout: 30))
        capture("20-failed")
        press(app.navigationBars.buttons.firstMatch)
        sleep(1)
        capture("21-failed-card")
    }

    private func fillTheList() {
        guard ProcessInfo.processInfo.environment["APPEARANCE"] != "dark" else { return }

        for name in ["web-01", "web-02", "postgres", "backup", "Customer portal staging in Frankfurt"] {
            press(app.buttons["Add Host"])
            fill(app.textFields["Address"], "10.0.4.12")
            fill(app.textFields["Name (optional)"], name)
            press(app.buttons["Save"])
            sleep(1)
        }

        capture("22-many-hosts")
        app.swipeUp()
        sleep(1)
        capture("23-many-hosts-scrolled")
        app.swipeDown()
        sleep(1)
    }

    private func lock() {
        let password = "correct horse battery"

        press(tab("Settings"))
        app.swipeUp()
        press(app.buttons["Set a Master Password"])
        fill(app.secureTextFields["New Password"], password)
        fill(app.secureTextFields["Repeat It"], password)
        capture("24-master-password")
        press(app.buttons["Save"])
        dismissPasswordOffer()
        sleep(2)
        capture("25-settings-with-password")
        press(app.buttons["Lock Now"])
        sleep(2)
        capture("26-locked")
        fill(app.secureTextFields["Master Password"], "wrong password")
        press(app.buttons["Unlock"])
        sleep(3)
        capture("27-wrong-password")
        fill(app.secureTextFields["Master Password"], password)
        press(app.buttons["Unlock"])
        XCTAssertTrue(app.buttons["Lock Now"].waitForExistence(timeout: 20))
        capture("28-unlocked")
    }

    private func addHost(name: String, folder: String, port: String = "2222") {
        press(app.buttons["Add Host"])
        fill(app.textFields["Address"], "127.0.0.1")
        fill(app.textFields["Name (optional)"], name)
        fill(app.textFields["Port"], port)
        fill(app.textFields["Username"], "demo")
        fill(app.secureTextFields.firstMatch, "demo")

        if folder == "Work" { capture("02-new-host") }

        press(app.buttons["More Options"])
        fill(app.textFields["Folder"], folder)

        if folder == "Work" { capture("34-new-host-options") }

        press(app.buttons["Save"])
        dismissPasswordOffer()
        XCTAssertTrue(app.staticTexts[name].waitForExistence(timeout: 10), app.debugDescription)
    }

    private func connect(to name: String) {
        press(app.staticTexts[name])

        let trust = app.alerts.buttons["Trust and Connect"]

        guard trust.waitForExistence(timeout: 20) else {
            XCTFail(app.debugDescription)
            return
        }

        capture("04-trust")
        trust.tap()

        let escape = app.buttons["esc"].firstMatch

        guard escape.waitForExistence(timeout: 30) else {
            XCTFail(app.debugDescription)
            return
        }

        sleep(3)
        capture("05-terminal")

        for key in ["l", "s"] { press(app.keys[key]) }
        press(app.keyboards.buttons.matching(NSPredicate(format: "label ==[c] 'return'")).firstMatch)
        sleep(1)
        capture("06-terminal-typed")

        press(app.buttons["Hide the Keyboard"])
        sleep(1)
        capture("07-terminal-full")
        browseSessions()
    }

    private func browseSessions() {
        press(app.navigationBars.buttons.firstMatch)
        sleep(1)
        capture("08-open-session")

        press(app.staticTexts["Raspberry Pi"])
        XCTAssertTrue(app.buttons["esc"].firstMatch.waitForExistence(timeout: 30))
        sleep(2)
        capture("09-two-sessions")

        press(app.buttons["Production, Connected"])
        sleep(2)
        XCTAssertTrue(app.keyboards.firstMatch.exists)
        capture("15-changed-session")

        press(app.navigationBars.buttons.firstMatch)
        sleep(1)
        capture("16-session-cards")
        press(app.buttons["Work"])
        sleep(1)
        capture("17-folder")
    }

    private func addKey() {
        press(tab("Keys"))
        press(app.buttons["Generate a Key"])
        fill(app.textFields["Name"], "iPhone")
        capture("35-new-key")
        press(app.buttons["Save"])
        sleep(2)
        capture("10-keys")
    }

    private func browseSettings() {
        press(tab("Settings"))
        sleep(1)
        capture("11-settings")
        press(app.staticTexts["Theme"])
        sleep(1)
        capture("12-themes")
        press(app.navigationBars.buttons.firstMatch)
    }

    private func search() {
        press(tab("Search"))
        sleep(1)
        capture("13-search")
        fill(app.searchFields["Name, address or folder"], "rasp")
        XCTAssertTrue(app.staticTexts["Raspberry Pi"].waitForExistence(timeout: 5))
        XCTAssertFalse(app.staticTexts["Production"].exists)
        capture("14-search-typed")
    }

    private func tab(_ name: String) -> XCUIElement {
        app.tabBars.buttons[name].firstMatch
    }

    private func fill(_ field: XCUIElement, _ text: String) {
        let target = field.firstMatch
        XCTAssertTrue(target.waitForExistence(timeout: 10), app.debugDescription)

        for _ in 1...5 {
            target.tap()
            guard !waitForFocus(target) else { break }
        }

        target.typeText(text)
    }

    private func waitForFocus(_ field: XCUIElement) -> Bool {
        let focused = XCTNSPredicateExpectation(predicate: NSPredicate(format: "hasKeyboardFocus == true"), object: field)
        return XCTWaiter.wait(for: [focused], timeout: 3) == .completed
    }

    private func dismissPasswordOffer() {
        let later = XCUIApplication(bundleIdentifier: "com.apple.springboard").buttons["Not Now"]
        guard later.waitForExistence(timeout: 2) else { return }
        later.tap()
    }

    private func press(_ element: XCUIElement) {
        guard element.firstMatch.waitForExistence(timeout: 10) else {
            XCTFail("Not on screen: \(element)")
            return
        }

        element.firstMatch.tap()
    }

    private func capture(_ name: String) {
        let shot = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        shot.name = "\(name)-\(ProcessInfo.processInfo.environment["APPEARANCE"] ?? "light")"
        shot.lifetime = .keepAlways
        add(shot)
    }
}
