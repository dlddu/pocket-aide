// 검증 시나리오: 없음 (스모크/인프라)
package com.dlddu.pocketaide.e2e

import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import androidx.test.uiautomator.By
import androidx.test.uiautomator.UiDevice
import androidx.test.uiautomator.Until
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assume.assumeTrue
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import java.util.regex.Pattern

/** Driven by scripts/ci/android-self-update.sh, which installs the old build and judges the outcome after the system has killed this process. */
@RunWith(AndroidJUnit4::class)
class SelfUpdateTest : E2eTest() {
    private val path = InstrumentationRegistry.getArguments().getString("selfUpdate")
    private val device = UiDevice.getInstance(InstrumentationRegistry.getInstrumentation())

    @Before
    fun onlyWhenAsked() = assumeTrue(path != null)

    @Test
    fun replacesItselfWithTheNewerBuild() {
        launchSignedIn()
        if (path == "agent") {
            askAsAgent()
        } else {
            compose.waitForText(MESSAGE, "새 버전 2001을 설치할 수 있습니다.", 30_000)
            compose.tap(ACTION)
            tapInstaller("cancel")
            compose.waitForText(MESSAGE, "새 버전 2001을 설치할 수 있습니다.", 30_000)
            compose.tap(ACTION)
        }
        tapInstaller("update|install")
        Thread.sleep(60_000)
    }

    private fun askAsAgent() {
        val api = BackendApi.signIn()
        val caller = api.issueApprovalKey("self-update-${E2e.uniqueToken()}")
        val bearer = "Bearer ${caller.key}"
        val listed = requireNotNull(BackendApi.perform("GET", "/api/external/app-updates", bearer, null).json)
        val phone = listed.getJSONArray("installations").getJSONObject(0)
        assertEquals(2000, phone.getInt("version_code"))
        val body = JSONObject()
            .put("installation_id", phone.getString("installation_id"))
            .put("version_code", listed.getJSONObject("latest_release").getInt("version_code"))
            .put("requester", "e2e")
        assertEquals(201, BackendApi.perform("POST", "/api/external/app-updates", bearer, body).status)
        assertEquals("asking twice joins the same update", 200, BackendApi.perform("POST", "/api/external/app-updates", bearer, body).status)
    }

    private fun tapInstaller(label: String) {
        val button = device.wait(
            Until.findObject(By.pkg(Pattern.compile(".*packageinstaller")).text(Pattern.compile("(?i)($label)")).clickable(true)),
            90_000,
        )
        assertNotNull("the system should ask with a '$label' button", button)
        button.click()
    }

    private companion object {
        const val MESSAGE = "AppUpdateBanner.message"
        const val ACTION = "AppUpdateBanner.action"
    }
}
