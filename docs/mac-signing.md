# Signing the Mac app with Apple

Until this is done, the Mac app is built **unsigned**: macOS warns the first time it's opened, and asks again after each update whether the app may accept incoming network connections. Once you've added five secrets to the GitHub repository, every build signs the app with your Apple certificate and has Apple check it (notarization). macOS then opens it straight away, and copies already installed switch over by themselves at their next update.

You need a Mac for steps 2 and 3, and about an hour (plus a day or two for Apple to approve your membership).

## 1. Join the Apple Developer Program

1. Go to [developer.apple.com/programs](https://developer.apple.com/programs/) and click **Enroll**.
2. Sign in with your Apple Account (turn on two-factor authentication if asked), and enroll as an **Individual**.
3. Pay the yearly fee (99 US dollars), and wait for the email that says your membership is active.

## 2. Make the Developer ID Application certificate

1. On your Mac, open **Keychain Access** (in Applications → Utilities).
2. Choose **Keychain Access → Certificate Assistant → Request a Certificate From a Certificate Authority**. Enter your email address and name, choose **Saved to disk**, and save the file.
3. Go to [developer.apple.com/account/resources/certificates](https://developer.apple.com/account/resources/certificates/list) and click **+**.
4. Choose **Developer ID Application** (not "Developer ID Installer"), click **Continue**, upload the file you saved, and download the certificate.
5. Double-click the downloaded file. It goes into Keychain Access, under **My Certificates**, as "Developer ID Application: *your name* (*TEAM ID*)".

## 3. Export it as a .p12 file, and turn that into text

1. In Keychain Access, under **My Certificates**, right-click **Developer ID Application: …** and choose **Export**.
2. Choose the format **Personal Information Exchange (.p12)**, save it as `certificate.p12` on your Desktop, and pick a password for it. Keep that password: it's a secret below.
3. Open **Terminal** and paste this line, then press Return:

   ```
   base64 -i ~/Desktop/certificate.p12 | pbcopy
   ```

   The certificate is now on the clipboard as text, ready for step 6 (paste it in before you copy anything else).

## 4. Make an app-specific password

1. Go to [account.apple.com](https://account.apple.com) and sign in.
2. Under **Sign-In and Security**, click **App-Specific Passwords**, then **+**.
3. Call it "Easy Game Server builds" and copy the password it shows (like `abcd-efgh-ijkl-mnop`).

## 5. Find your Team ID

Go to [developer.apple.com/account](https://developer.apple.com/account) and scroll to **Membership details**. The **Team ID** is 10 letters and digits, like `A1B2C3D4E5`. (It's also in brackets at the end of the certificate's name.)

## 6. Add the five secrets on GitHub

In the repository on GitHub, go to **Settings → Secrets and variables → Actions** and click **New repository secret** for each of these. The names must be exactly as written:

| Name | Value |
| --- | --- |
| `MAC_CERT_P12_BASE64` | the text from step 3 (paste it) |
| `MAC_CERT_PASSWORD` | the password you picked for the .p12 file in step 3 |
| `APPLE_ID` | the email address of your Apple Account |
| `APPLE_TEAM_ID` | your Team ID from step 5 |
| `APPLE_APP_PASSWORD` | the app-specific password from step 4 |

That's it. The next build signs and notarizes the Mac app; in its **Tests and app (Mac)** job, the steps that say "when the Apple secrets are set" now run. Delete `certificate.p12` from your Desktop afterwards.

## If something goes wrong

- **"The secret … is missing"**: one of the five secrets isn't there or is misspelled. To go back to unsigned builds, delete `MAC_CERT_P12_BASE64`.
- **"holds no Developer ID Application certificate"**: the .p12 is the wrong kind of certificate, or was exported without its private key. Export it again from **My Certificates** (not **Certificates**).
- **"Apple didn't notarize the Mac app"**: Apple's reason is in the log just above. If it says the password or account is wrong, make a new app-specific password (step 4).
- The certificate lasts five years. When Apple renews it, repeat steps 2, 3 and 6 for `MAC_CERT_P12_BASE64` and `MAC_CERT_PASSWORD`.
