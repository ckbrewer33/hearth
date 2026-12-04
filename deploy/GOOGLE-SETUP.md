# Connecting Google

Hearth can show Google Calendars on the wall and keep the grocery list in step
with a Google Tasks list. Google makes every app that reads calendars register
itself, so you register your own copy of Hearth in your own Google account.
It's free, and takes about ten minutes, once.

Settings → Google in Hearth shows these same steps.

## 1. Register Hearth with Google

Sign in to <https://console.cloud.google.com> as the Google account whose
calendars you want on the wall.

1. **Create a project.** Use the project picker at the top, then **New project**,
   and name it `Hearth`. Make sure it's selected afterwards.
2. **Turn on the two APIs.** Go to **APIs & Services → Library**. Search for
   **Google Calendar API** and press **Enable**, then do the same for
   **Google Tasks API**.
3. **Describe the app.** Open **Google Auth Platform** (it used to be called the
   "OAuth consent screen") and press **Get started**:
   - App name: `Hearth`, support email: yours.
   - Audience: **External**.
   - Contact information: your email again. Agree to the policy and **Create**.
4. **Publish it.** Under **Audience**, press **Publish app** and confirm, so the
   publishing status reads **In production**.
   While it says "Testing", Google ends Hearth's access every 7 days and you'd
   have to connect again each week. Publishing doesn't make anything public:
   only people who sign in and approve it can use it, and that's only you.
5. **Make a client.** Under **Clients**, press **Create client**:
   - Application type: **Desktop app** (not "Web application"; see below).
   - Name: `Hearth`.
   - Press **Create** and copy the **Client ID** and **Client secret**.

## 2. Give Hearth the client

Open Hearth's Settings → Google from any browser (a laptop is easiest for
pasting), paste the client ID and secret, and press **Save**.

## 3. Connect

Google only finishes a desktop app's sign-in on the computer the app runs on,
so press **Connect Google** in a browser that reaches Hearth as
`localhost`. Either:

- **On the wall itself:** Settings → Google → Connect Google, typing your Google
  password with the on-screen keyboard (or a keyboard plugged into the Pi); or
- **From a laptop, through an SSH tunnel** (easier):

  ```bash
  ssh -L 8081:localhost:8080 pi@hearth.local   # leave this running
  ```

  Then open <http://localhost:8081/settings/google> on the laptop and press
  **Connect Google** there. Close the tunnel once it says Connected.

Google shows **"Google hasn't verified this app"**. That's expected: you made
it, and Google hasn't reviewed it. Press **Advanced**, then **Go to Hearth
(unsafe)**, and allow both permissions. You're returned to Hearth.

## 4. Choose what to show

- **Settings → Calendar:** tick the calendars for the wall. Give one to a family
  member and its events wear their colour.
- **Settings → Groceries:** pick the Google Tasks list to keep the grocery list
  in. Make one called "Groceries" in the Google Tasks app first if you like.

## Good to know

- **What Hearth can do with your account:** read your calendars (not change
  them), and read and change your Google Tasks. The refresh token is stored
  in Hearth's database on the Pi (`/var/lib/hearth/hearth.db`). Anyone who can
  read that file can use those two permissions, so keep the Pi's login
  private.
- **Removing access:** Settings → Google → Disconnect forgets the token. To
  cancel it at Google's end too, remove Hearth at
  <https://myaccount.google.com/permissions>.
- **How often:** the calendar is copied every 5 minutes and the grocery list
  syncs every 30 seconds, plus a couple of seconds after each change on the
  wall.
- **Ticked items:** a task ticked off in the Tasks app is ticked on the wall
  too. "Clear checked" on the wall deletes the ticked tasks from Google.
  Old ticked tasks already in the list when you link it aren't brought in.
- **"Google withdrew Hearth's access":** the password changed, access was
  removed, or the app is still in "Testing" (step 4). Press Connect again.
- **Why "Desktop app"?** A "Web application" client needs a public https
  address for Google to send you back to, and a Pi on a home network doesn't
  have one. Desktop clients may come back to `localhost` instead, which is why
  step 3 needs the wall or a tunnel.

## Trying it without a Google account

`make dev-fake` runs Hearth against a pretend Google (`cmd/fakegoogle`) with a
separate database, `data/fake.db`. Use client ID `fake-client-id` and secret
`fake-client-secret`; Connect signs in at once. The fake has sample calendars
and a Groceries list, and accepts "phone" edits:

```bash
curl 'http://127.0.0.1:9999/phone/tasks?list=groceries'
curl -X POST 'http://127.0.0.1:9999/phone/add?list=groceries&title=Butter'
curl -X POST 'http://127.0.0.1:9999/phone/tick?list=groceries&title=Butter'
curl -X POST 'http://127.0.0.1:9999/phone/delete?list=groceries&title=Butter'
```
