# Easy Game Server

Run game servers for your friends on a spare Windows PC or Mac, such as an old Mac Pro, and look after them with a simple app on that computer. Several games can run at the same time. Friends who help run it use the same app through an IP KVM or remote desktop. Nobody needs to touch a command line.

(This app used to be called Valheim Easy Server, because Valheim was the only game. Only the name changed: the files, folders and update channel are the same, so an older copy updates itself to this one and keeps its worlds and settings.)

![The control panel's home page](docs/screenshots/home.png)

*The screenshots show the Valheim pages, which are still the same. The sidebar around them now lists every game, as described below.*

## Games

| Game | Windows | Mac |
|---|---|---|
| Valheim | yes | yes |
| Minecraft: Java Edition | yes | yes (on a macOS that can run the Java it needs) |
| Terraria | yes | yes |
| Necesse | yes | yes |
| Vintage Story | yes | **Needs Windows** |
| Project Zomboid | yes | **Needs Windows** |
| Enshrouded | yes | **Needs Windows** |
| Core Keeper | yes | **Needs Windows** |
| Palworld | yes | **Needs Windows** |
| Satisfactory | yes | **Needs Windows** |
| Windrose | yes | **Needs Windows** |

Valheim is the one that has been running for a long time. The other games are new and marked **Preview** in the app: they should work but are still being tested with real servers, so tell the owner if anything looks wrong. A game that can't run on this computer is still listed under **Add a game**, grayed out, with **Needs Windows**.

Each game runs its own dedicated server program, which the app downloads and sets up for you. Minecraft is the plain Java server from Mojang, with no mods yet.

## How the control panel is laid out

- **Overview** is the first page. It shows the games you're playing now as cards (status, world, how to join, who's online, **Start**, **Stop** and **Copy**), then any other game that is running, then the games that aren't. A memory bar shows how much each running game uses.
- **Active and Inactive.** The sidebar lists the games in two lists you can open and close (the app remembers which are open). **Active** has the games you've starred, plus any game that is running (an unstarred game that is running is there only while it runs). **Inactive** has the rest.
- **Stars** mean "what we're playing now". Click the star next to a game to star it. You can star several games, and the star is saved for each game. Starring a game also gives it its own Discord command (see [Starting a game from Discord](#starting-a-game-from-discord)).
- **A game's page** has tabs: Home, Worlds, Players, Stats, Mods (for games that have mods), Settings and Log. Home has a **How friends join** card written for that game.
- **+ Add a game** is at the bottom of the games. It shows whether the game runs on this computer, how big the download is, how much memory it needs and what friends need to join. Then it installs the server (and anything it needs, such as Java), and asks for a server name, a password and a world: a new one, or one from the owner's own copy of the game. A game you add is not starred until you star it. A game can be removed too; its worlds are kept as a backup.
- **App** at the bottom of the sidebar has **Discord**, **Sleep and waking** and **App settings**. The footer says which computer this is.
- The top bar says how many games are online and how many people are playing, and has the **Sleep** button.

## What it does

- **Start and stop with one button, for each game.** Stopping always saves the world first, in the way each game's own server wants to be stopped, just without a console window.
- **Several games at once.** Each game picks its own ports without clashing with the others, and shows them on its page. Ports you chose yourself are never moved. Before a game starts, the app checks there's enough memory left: if there isn't, it says so and lets you choose to stop another game first, start anyway, or cancel.
- **Friends outside your home.** The app opens the ports a game needs on your router by itself, where the router allows it (UPnP, NAT-PMP or PCP), and checks whether friends can reach it. When that can't be done, the game's Home page shows the router steps to follow by hand, with your computer's address filled in. There is no extra service in between: friends connect straight to your computer.
- **Stops itself when nobody's on.** A game that nobody has been on for an hour stops by itself, for every game, starred or not. Each game's **Settings** page can change that time or turn it off. A few games can't tell the app when people join or leave; for those, after 4 hours the app asks (in the game's Discord channel, or in the panel if it has none) whether anyone is still playing, and turns the game off 2 hours later if nobody answers.
- **Sleep, and wake with Wake-on-LAN.** The computer only goes to sleep when nobody is playing any game and nothing is downloading or backing up. See [Sleep and waking up](#sleep-and-waking-up).
- **Discord.** Each game can post when it's online, when it stops, and who died the most each day, in its own channel (a game without its own channel posts in the main one). Friends can start a game from Discord with a command for that game.
- **Players, stats and backups.** Each game has its own Players list, its own Stats (CPU, memory and network use for that game and the whole computer) and its own worlds, backups and log. The Overview shows who's online in every game.
- **Looks after itself.** It updates each game's server before it starts, restarts a game after a crash, and keeps the computer awake while people play. Closing the window doesn't stop anything, and the app picks the running games back up when it starts again.
- **Keeps itself up to date.** Every hour the app checks this project on GitHub for a newer version and installs it once nothing is in progress. Games keep running while the app restarts, so nobody is disconnected.
- **Only on this computer.** The control panel only works on the server computer itself, so there's no password to set up and nothing for strangers to reach. Friends use it through an IP KVM or remote desktop, the same way they'd use the computer.

What's special about Valheim is described in [Valheim](#valheim): join codes with crossplay, mods, world modifiers, a tutorial and player records.

| Tutorial | Worlds | Adding a world | Stats | Players |
|---|---|---|---|---|
| ![Tutorial](docs/screenshots/tutorial.png) | ![Worlds](docs/screenshots/worlds.png) | ![Adding a world](docs/screenshots/add-world.png) | ![Stats](docs/screenshots/stats.png) | ![Players](docs/screenshots/players.png) |

## Getting it

1. Open the [newest release](../../releases/latest) and download **ValheimEasyServer-windows.zip** (or **ValheimEasyServer-mac.zip** for a Mac: see [The Mac version](#the-mac-version)). The file names still say Valheim Easy Server, so older copies can keep updating themselves.
2. Unzip it. You get `ValheimEasyServer.exe` and `READ-ME-FIRST.txt`.

You only do this once: after that, the app [updates itself](#app-updates).

## Setting up the server computer (once)

1. Make a folder such as `C:\Game Server` and put `ValheimEasyServer.exe` in it. Everything goes in that folder: the servers, worlds, backups and logs. To move or back up the whole setup, copy the folder. If other people have their own Windows accounts on this computer, use a folder inside your own user folder instead (such as `C:\Users\you\Game Server`): every account can change a folder made directly on `C:\`. (If you already have a folder such as `C:\Valheim Server`, keep using it.)
2. Double-click `ValheimEasyServer.exe`. If Windows shows **"Windows protected your PC"**, click **More info → Run anyway**. The app isn't code-signed, so Windows doesn't recognize it yet.
3. The control panel opens in its own window. Click **+ Add a game**, pick a game and follow the steps: it downloads and installs the game's server (Valheim's is about 2 GB from Steam; you don't need to own the game on this PC), then asks for a server name, a password and a world. A password is generated for you, and friends need it to join.
4. Already have a world? Choose it when adding the game, or drop it on **Add a world** on the game's Worlds page (see [Valheim: worlds](#valheim-worlds) for what Valheim accepts).
5. Click **Start** on the game. When it says **Online**, friends can join.
6. Work through **Setup on this computer** on the game's Home page:
   - **Allow it through Windows Firewall.** Windows asks for permission; click Yes. If Windows showed its own firewall pop-up earlier and it was dismissed, this also fixes that.
   - **Router ports for friends outside your home**, which the app tries when the game starts.

   Then, under **App** in the sidebar:
   - **Sleep and waking → Turn on Wake-on-LAN**, so the IP KVM can wake the computer (see [below](#sleep-and-waking-up)).
   - **App settings → Start this app when Windows starts**, so everything comes back after a reboot.

The app lives next to the clock as a shield icon. Click the icon to open the panel. Right-click it for three things: **Open the control panel**, **Stop all games** (it asks first if anyone is playing) and **Quit**. Quit closes the app and leaves running games running; they are picked up again when the app starts.

## How friends join the game

Each game's **How friends join** card, on its Home page, says exactly what its friends do: the address to type in, the password if there is one, and what they need installed. A few things hold for every game:

- **Friends in your home** use the computer's address on your home network, which the card shows.
- **Friends outside your home** need the game's ports open on your router. The app does that by itself where the router lets it, and the card says whether it worked. If not, it shows the steps for your router. If your internet provider shares one internet address between many homes, friends outside can't reach a server here; ask the provider for a public IPv4 address. Games that join with a code (see Valheim below) still work.
- **Everyone needs the same game version** as the server. The app updates the server before each start, so friends just need to update their game.

### Valheim

- **Crossplay on (recommended, the default).** Friends enter the 6-digit **join code** in Valheim under *Join Game*, then the password. This works for Steam, Xbox, PlayStation 5, Switch 2 and Game Pass players, and needs **no router setup**. The code changes each time the server restarts. Valheim doesn't accept local network addresses for crossplay servers, so people in the same house use the code too.
- **Crossplay off (Steam only).** Friends join by address. Friends outside your home need **UDP ports 2456–2457** forwarded on your router to the server computer. The app opens them for you where the router allows it; otherwise the card shows the steps.

## The Mac version

The same app runs on a Mac with macOS 12 Monterey or newer, Intel or Apple silicon, so a 2013 Mac Pro (the "trash can") runs it on its last macOS, Monterey. The control panel is the same one, in your web browser. A Mac can host **Valheim, Minecraft: Java Edition, Terraria and Necesse**. The other games' servers only exist for Windows, so under **+ Add a game** they are grayed out with **Needs Windows**. (Minecraft shows that too on a Mac whose macOS can't run the Java the newest Minecraft needs.) Valheim runs its own Mac server, which Steam provides alongside the Windows and Linux ones, so crossplay join codes work too.

1. Download **ValheimEasyServer-mac.zip** from the [newest release](../../releases/latest) and open it. Drag **Valheim Easy Server** into **Applications**. (The app is called Easy Game Server now, but its file keeps the old name so Finder, Spotlight and Login Items, and copies that updated themselves, all agree on one app. The control panel says Easy Game Server.)
2. Open it from there. macOS won't open it the first time, because it isn't signed by Apple. On macOS 12 Monterey to 14 Sonoma, right-click the app, choose **Open**, then **Open**. On macOS 15 Sequoia and newer, click **Done**, then go to **System Settings → Privacy & Security** and click **Open Anyway**.
   (Running your own copy of this project? Once you add your Apple certificate as described in [Signing the Mac app with Apple](docs/mac-signing.md), each build is signed and notarized by Apple: macOS opens it straight away, and stops asking about network connections after each update.)
3. The control panel opens in your browser. From there it's the same as on Windows: click **+ Add a game** and pick a game (Valheim's server is about 2 GB from Steam; no Steam account needed), then work through **Setup on this computer** on its Home page.

What's different on a Mac:

- **The app has no window or Dock icon of its own.** It works in the background; open **Valheim Easy Server** again (from Applications) to get the control panel back. To close it, use **App → App settings → Folders and closing**.
- **Sleep** works as on Windows, and the Mac stays awake by itself while a game runs or friends play.
- **Wake-on-LAN** is macOS's **Wake for network access**. **Turn on Wake for network access** in Settings sets it (macOS asks for your password). Waking it from [Discord](#starting-a-game-from-discord) works the same way as on Windows.
- **The firewall** is off on a Mac unless you turned it on. If it's on, the app asks to let friends through it.
- **After each update, click Allow.** The app isn't signed by Apple, so macOS treats an updated app as a new one and asks again: "Do you want the application to accept incoming network connections?" Click **Allow**. Until you do, the Mac blocks `/cmnd sleep` and the wake signals from Discord. The panel reminds you after the first start and after each update, until you click **Dismiss**.
- **Everything is in** `~/Library/Application Support/ValheimEasyServer` (the servers, worlds, backups and logs), rather than next to the app. The folder keeps its old name on purpose.
- **Valheim's mods** work as on Windows. BepInEx's loader for Macs is built for the newest macOS only, so the app brings its own copy of it, built for macOS 11 and later ([UnityDoorstop](https://github.com/NeighTools/UnityDoorstop), LGPL 2.1; its license is in the app).
- **The app updates itself** like the Windows one, as long as it's been moved out of Downloads (for example into Applications).

Moving from the Windows version: on its Worlds page, click **Download** on each world, and drop the zips on **Add a world** on the Mac.

## Posting in Discord

Each game can post in a Discord channel when it's online, when it stops, and who died the most each day. Under **App → Discord**, **The main channel** takes one channel's webhook link, and **Where each game posts** lets a game use a channel of its own. A game without a channel of its own posts in the main one. For Valheim, the post carries the join code, which changes every time the server starts, so it's worth having. A webhook lets the app post in that one channel, with no bot to set up:

1. In Discord, click the gear next to the channel's name (**Edit Channel**).
2. Open **Integrations** and click **Create Webhook** (or **Webhooks**, then **New Webhook**).
3. Click the new webhook, name it (for example "Valheim") and click **Copy Webhook URL**.
4. Paste it in the app, click **Send a test**, look in the channel, and save.

Only people who manage the Discord server see Integrations; anyone else can ask the server's owner for the link. Through an IP KVM, use the KVM's paste feature, or open Discord in a browser on the server computer and copy the link there.

Each time a game is online, its channel gets a message. This is what Valheim's looks like (other games' say how to join them instead of a join code):

> 🟢 **Valheim with Friends** is online<br>
> World: Midgard<br>
> Join code: **482913**<br>
> Mods: [Advanced Portals](https://thunderstore.io/c/valheim/p/RandyKnapp/AdvancedPortals/) 1.2.1<br>
> 📦 Mods code: `01a19ac7-8a3b-2b3c-26bf-001c27524e43`<br>
> 📢 **Before you join:** update Valheim to 1.0.21, update Advanced Portals to 1.2.1.<br>
> <sub>In Valheim, go to Join Game and join by code. Install the mod first: in the r2modman or Gale mod manager, import the mods code as a new profile.</sub>

- **Before you join** appears when something changed since your friends last played: a newer Valheim, an updated mod, a mod added to or dropped from the world, or a new password. It says what to do, and stays until someone has joined since.
- **Include the password** adds the password, hidden as a spoiler until it's clicked. Turning it on while the server is online posts the message again, with the password. Only turn it on if the channel is just for your friends.
- **Also post when the server stops** (on by default) says when the server stops, restarts, crashes or the computer goes to rest, so nobody tries a code that no longer works.
- **Post who died the most each day** (on by default) ends the day with a message like this, at 23:59, if anyone played that day:

  > 💀 **Bjorn** died the most today: 5 times<br>
  > <sub>Also died: Astrid 3, Sigrid 1 · Longest life: Astrid, 2 h 10 min</sub>

  When nobody died, it says so. A small line at the end says something silly, and often a bit rude, about one or two random players that day. Under **App → Settings**, **Keep the daily post’s jokes family-friendly** limits it to the clean ones. If the computer goes to rest before 23:59 (for example after `/cmnd sleep`), the message is posted just before it does, and again at the end of the day only if more happened. If the computer was off at 23:59, the message comes once it's back, about "yesterday".
- The **How friends join** card shows when the code was posted, or why it couldn't be. If Discord can't be reached, the app tries again for a couple of minutes.
- Turning it on while the server is online posts the code straight away. If the app is closed and opened again while the server runs, the code isn't posted twice.
- With Crossplay off, the message has the server's internet address instead of a join code. Nobody gets pinged by the message.

## Starting a game from Discord

Each **starred** game has its own command in your Discord: **/valheim**, **/minecraft**, **/terraria** and so on. Friends type it in that game's channel. If the server computer is asleep, it wakes up and only that game starts, and the bot's answer changes to say so once the game is ready, usually within a few minutes. If the game is already up, the bot says so, with how many are playing. A game's command only works in that game's channel. Starring or unstarring a game adds or removes its command, and a game that isn't starred has none.

One more command, **/cmnd**, is about the server computer rather than a game, and works in any of those game channels. **/cmnd wake** wakes the computer and starts whichever game was played last (every game that was running when it went to sleep, or the last one that was online). **/cmnd sleep** puts the computer to sleep: the running games save and stop first. If anyone is still playing, it doesn't do it: the app says so in that game's channel and stays awake (the Sleep button in the panel still works). /cmnd isn't offered until at least one game is starred. The app signs the sleep request with a secret it shares only with its own waker, so nothing else on your network can send one, and it never wakes a computer that is already asleep. The bot's reply then says whether the computer heard it: "going to sleep", "someone is still playing", or, after a minute with no answer, that it may be asleep already or its firewall is blocking the app. The app also posts in the main channel when it goes to sleep, or why it ignored a request. The **Start games from Discord** card on the app's **Discord** page shows the helper's health: its version, whether its sleep key matches, the last `/cmnd sleep` the app heard and when the computer last woke up.

If there isn't enough memory to start the game, it doesn't start, and the bot says so and lists what is running.

Waking a computer takes something on the home network that's always on. A JetKVM is, so the app puts a small program on it, the waker, which stays in Discord as your bot. When someone types a command, the waker sends the computer the same Wake-on-LAN signal as the JetKVM's own Wake-on-LAN button, and the app starts that game when it hears it. The JetKVM's own Wake-on-LAN button, which has no command, wakes the computer and starts the games that were running before it went to sleep (if none were, it just wakes).

Set it up under **App → Discord → Start games from Discord**:

1. **Make a Discord bot.** Open [discord.com/developers/applications](https://discord.com/developers/applications), click **New Application** and call it, for example, "Valheim". Click **Bot**, then **Reset Token**, and copy the token into the app. Nothing else there needs changing.
2. **Let the app into the JetKVM.** Type the JetKVM's address in the app (it shows on the JetKVM's little screen). On the JetKVM's page, go to **Settings → Advanced**, turn on **Developer Mode**, paste the app's key into **SSH Public Key** and click **Update SSH Key**. The app shows the key with a **Copy** button, and can post it in your join-code channel if you're setting the JetKVM up from another computer. Open the JetKVM by its local address in your browser, not through the JetKVM cloud site, which hides the SSH key box.
3. Click **Install on the JetKVM**. The app checks the token with Discord, copies the waker to the JetKVM and starts it. From then on it starts by itself whenever the JetKVM does.
4. **Add the bot to your Discord server** with the link the app shows next. Someone who manages the Discord server has to open it. The commands appear straight away.

Then:

- If the app asks, click **Allow through Windows Firewall**, so it hears the wake signal once the computer is awake.
- Test it once: click **Sleep**, wait a minute, and type a game's command in Discord.

Good to know:

- With a channel set for posting, the bot only answers in that channel's Discord server. Without one, it answers in any Discord server it's added to.
- Everyone in your Discord server can use the commands. They only wake the computer and start that game; they can't stop a game or change anything.
- The app keeps the waker up to date: when the app updates itself, when you star or unstar a game, and when this computer's network address changes. If the JetKVM gets a new address, type it in **Change the bot token or the JetKVM's address** and click **Install again**.
- The JetKVM needs its system at version 0.2.7 or newer (**Settings → General → Update** on the JetKVM), which starts the waker when the JetKVM restarts.

## Looking after the server through an IP KVM

The app is made to be used on the server computer itself, so anyone who can see its screen and use its keyboard and mouse can run it, including friends connected through an IP KVM or remote desktop.

- The control panel is the **Easy Game Server** window. If it was closed, click the shield icon next to the clock or double-click `ValheimEasyServer.exe` again.
- New to the panel? On Valheim's Home page, click **Tutorial**, next to **Start**.
- Files you drop on **Add a world** must be on the server computer. Bring them over on a USB stick, through the KVM's virtual drive if it has one, or by downloading them there from a chat or cloud drive.
- After **Sleep**, wake the computer with the KVM's Wake-on-LAN, or type a game's command in Discord if [that's set up](#starting-a-game-from-discord). The address the KVM needs is under **App → Sleep and waking → Wake-on-LAN**.
- **Download** saves files on the server computer, because that's the computer the KVM shows. It asks where to save: choose a cloud-drive folder (such as OneDrive) or a USB stick, so you can get the file on your own PC.

## Valheim: worlds

Every game has its own **Worlds** tab, with its worlds, backups, and (where the game allows it) a way to bring in a world from the owner's own copy of the game. Each game has many worlds and runs one at a time. Removing a game keeps its worlds as a backup. What follows is what Valheim's Worlds page does.

- **Play a world:** on the Worlds page, click **Play this world**, or **Switch to this world** while the server runs. The server saves, restarts with that world, and is back in about a minute.
- **New world:** click **Create a new world**, pick a name and optionally a difficulty and mods. The server creates it with a random seed when it starts. Making it takes a few minutes, longer on an older computer or with mods that add places: the panel says **Making the new world** until friends can join. For a specific seed, create the world in Valheim on your own PC and add it.
- **Difficulty:** each world's ⋯ menu has **Difficulty**, with Valheim's presets (Casual, Hard, Hammer and so on), the combat, death penalty, resources, raids and portals modifiers, and the switches No build cost, Raids based on each player's progress, Passive enemies, No map and **Fire hazard** (fire spreads to wood everywhere, not just in the Ashlands, so buildings can burn down). Changes apply the next time the server starts that world. Valheim keeps switches in the world, so once a switch that was on is unticked, the server resets that world's difficulty each time it starts (`-resetmodifiers`) and then applies what the dialog shows. Boss progress isn't affected.
- **Add a world from someone's PC:** on that PC, press <kbd>Windows</kbd>+<kbd>R</kbd>, paste `%userprofile%\AppData\LocalLow\IronGate\Valheim\worlds_local` and press Enter. In Valheim 1.0 each world is a **folder** there. Older worlds are two files, `Name.fwl` and `Name.db`, which the server converts to the 1.0 format the first time it loads them. Bring the folder, the two files or a zip of either to the server computer, then drop it anywhere on the app, or use **Choose a world folder** under **Add a world**. The app finds the world, even inside a whole `worlds_local` folder full of Valheim's backups, and puts it in the server's worlds folder. Worlds saved in Steam Cloud must first be moved to local saves in Valheim (*Manage saves*).
- **Same name as a world on the server:** the app asks whether to **replace the server's copy** or **keep both** (older-format worlds only; the new one gets a name like "Midgard 2"). It shows when each copy was last saved. Replacing makes a backup of the server's copy first. If that world is running, the server saves, stops, swaps in the new copy and starts again.
- **First world on a new server:** it becomes the world the server plays.
- **Download a world:** the **Download** button on its card saves it as a zip named after the world and the date, such as `Midgard 2026-10-23.zip`. A Save window asks where to put it: a USB stick, a cloud-drive folder or the Desktop. The zip contains a short note on how to play the world in Valheim on your own PC, and it can be dropped on **Add a world** on another server. If the server is playing that world, the zip has it as of the last save (the server saves every 15 minutes by default).
- **Backups:** each world's ⋯ menu has **Backups**, where you can restore or download any backup. Restoring keeps a copy of the current world first.

## Valheim: mods

Valheim's pages have a **Mods** tab. Each world's card on the Worlds page has a **Mods** line: click **Add mods** (or **Change**) and tick the ones to play that world with. **Create a new world** has the same list.

| Mod | What it does | Players |
|---|---|---|
| [Riverheim](https://thunderstore.io/c/valheim/p/Gurebu/Riverheim/) by Gurebu | Shapes the land differently: bigger continents, rivers that fork and join, bigger mountains and lakes. **New worlds only.** | Needed to join, same version as the server |
| [More World Locations](https://thunderstore.io/c/valheim/p/warpalicious/More_World_Locations_AIO/) by warpalicious | 190 new places to explore in every biome: ruins, towers, camps and two dungeons, with traders and trainers (Blacksmith Stones, skill books), shipping ports, shrines and waystones. **Best on new worlds.** | Needed to join, same version as the server |
| [Advanced Portals](https://thunderstore.io/c/valheim/p/RandyKnapp/AdvancedPortals/) by RandyKnapp | Three portals that let metal through: the Ancient Portal takes copper and tin, the Obsidian Portal iron, the Black Marble Portal anything. | Needed to join |
| [Plant Everything](https://thunderstore.io/c/valheim/p/Advize/PlantEverything/) by Advize | The cultivator plants berry bushes, mushrooms, flowers and trees it normally can't. | Recommended: needed to plant the extra things |
| [Heightmap Unlimited](https://thunderstore.io/c/valheim/p/Digitalroot/Heightmap_Unlimited_JvL/) by Digitalroot | Raise and dig the ground as far as you like (200 m either way by default). | Recommended: needed to go past the normal limit |
| [Seasonality](https://thunderstore.io/c/valheim/p/RustyMods/Seasonality/) by RustyMods | Winter, spring, summer and fall: colors, textures and weather change as the in-game days pass. | Needed to join |
| [Gamma of Night Lights](https://thunderstore.io/c/valheim/p/shudnal/GammaOfNightLights/) by shudnal | Darker nights with real moonlight, adjustable brightness indoors and out, and longer or shorter days and nights. | Recommended: needed to see the difference |
| [FarLands](https://thunderstore.io/c/valheim/p/Ivvty/FarLands/) by Ivvty | See mountains, coasts and forests all the way to the horizon, drawn from the world's own land, trees and rocks. | Optional, just for each player's own game: the server doesn't use it |
| [Equipment and Quick Slots](https://thunderstore.io/c/valheim/p/RandyKnapp/EquipmentAndQuickSlots/) by RandyKnapp | Worn items get their own slots (head, chest, legs, shoulders, belt, trinket), plus up to six quick slots with hotkeys. | Optional, just for each player's own game: the server doesn't use it |

How it works:

- Mods belong to a world. When the server starts a world, the app downloads that world's mods, with what they need (the BepInEx mod loader and libraries such as Jötunn), into the server folder, laid out the way mod managers do it. With **Update the server before it starts** on, it keeps them up to date too. BepInEx's console window is turned off, because the server runs without a window.
- Every mod here is on Thunderstore and has been updated since Valheim 1.0 (9 September 2026). Mods that haven't, or that Thunderstore only has an out-of-date copy of, aren't offered. A world saved with a mod this version no longer offers simply plays without it, and the app deletes that mod's files from the server folder the next time the server starts.
- Only the world's own mods are loaded: mods installed for other worlds wait in `BepInEx\plugins-off`, which BepInEx doesn't read. A world without mods runs plain Valheim, with the mod loader switched off. The files stay, so switching back is quick. Things built with a mod, such as its portals, don't work while it's off.
- **Riverheim** changes how the land is generated, so pick it under **Create a new world**. A world made with Riverheim always needs it, and a world made without it won't load with it. The app asks before Riverheim is turned on or off for a world that already exists (for example a Riverheim world from someone's own game).
- **More World Locations** adds its places when a world is created, so pick it under **Create a new world** too. A world that already exists still loads with it but doesn't get the new places (the mod's author adds them to old worlds with the Upgrade World mod and console commands, which the app doesn't do), and the app says so when it's turned on for one. A world made with it needs it to keep its places. It's a big download, about 260 MB, so the first start with it takes a while; the start shows how far the download has got.
- More World Locations sends its author one anonymous ping each time the server (or a player's game) starts: the mod's name and version and a random ID. To stop it on the server, set `Enabled = false` under `[Analytics]` in `BepInEx\config\warpalicious.More_World_Locations_AIO.cfg`.
- **FarLands** only changes what each player sees, so the server never downloads it and doesn't need a restart when it's turned on or off. Ticking it for a world tells players about it: the player pop-up marks it **Just for your game**, and the Discord post lists it as optional. Players can join with or without it.
- **Players install the mods too.** Valheim can't send mods to players when they join, so each player installs them once:
  1. Install a free mod manager: [Gale](https://thunderstore.io/c/valheim/p/Kesomannen/GaleModManager/) or [r2modman](https://thunderstore.io/c/valheim/p/ebkr/r2modman/).
  2. Choose Valheim and import a new profile from the **mods code** (in r2modman: **Import / Update → From code**, paste the code, then **Continue → Import → Import new profile**; in Gale: import a profile from code). It installs every mod the world uses, at the server's versions, with BepInEx and anything else they need. Or make a profile and search for each mod.
  3. Start Valheim from the mod manager (**Launch game** in Gale, **Start modded** in r2modman), then join as usual.

  The mods code is made when the server starts a world with mods: the app puts a mod manager profile with exactly that world's mods on Thunderstore, the way r2modman's "Export profile as code" does. It's shown on the **How friends join** card (with a **Copy** button) and in the Discord post. The same mods at the same versions keep the same code; when a mod is updated or the world's mods change, there's a new one. Thunderstore forgets codes after a while, so the app checks its saved code still works before posting it.

  The mods marked "Needed to join" check this when someone joins and turn away players who don't have them. If joining fails because the versions don't match, the player updates the mods in their mod manager: the server keeps them up to date. When the server updates Valheim or a mod, or the world's mods change, the **How friends join** card and the Discord post remind friends what to do before joining, for example "update Seasonality to 3.8.6". Players who also play Riverheim-free worlds use a separate profile for those.

  While a modded world is selected or running, the **How friends join** card on the Home page has a **Which mods do I need?** button. It opens a pop-up with each mod, whether it's needed, its version on the server, its download page and these steps. A world card's **Player instructions** link opens the same pop-up, and so does adding mods. Xbox, PlayStation, Switch and Game Pass players can't use mods, so they can't join a world with a mod that's needed to join.
- Reports differ on whether crossplay join codes work with a modded server. If friends on PC can't join with the code, turn **Crossplay** off in Settings and join by address (friends outside your home then need UDP ports 2456–2457 forwarded on your router).
- Each mod's own settings are in the server folder's `BepInEx\config` folder, for example `randyknapp.mods.advancedportals.cfg` (portal costs and which items each portal allows). Settings marked as synced are sent to players who have the mod. Seasonality keeps its season textures in `BepInEx\config\Seasonality`; the app never overwrites a file someone has changed.

## Sleep and waking up

**Sleep** (top right on every page) saves every game that is running, stops it and puts the computer to sleep, which uses very little power and keeps the network port listening for Wake-on-LAN. The games that were running start again by themselves shortly after someone wakes the computer up with Wake-on-LAN. The app always asks first.

The computer also goes to sleep by itself, but only when nobody is playing any game for the idle time you set (under **App → Sleep and waking**) and nothing is downloading or backing up.

After someone wakes it up (with Wake-on-LAN, the power button, or its keyboard or mouse), the computer stays awake for at least 15 minutes, so friends have time to join, even if nobody touches it. (Left to itself, Windows goes back to sleep about two minutes after a Wake-on-LAN wake.) When Windows or macOS wakes the computer by itself, for updates or maintenance, the app leaves it alone: it goes back to sleep, and no game starts. The app also keeps the computer awake while a game runs and while it's busy with something such as starting or updating a server.

**Waking it with Wake-on-LAN** (for example from an IP KVM):

1. Connect the computer to the router with an Ethernet cable. Wake-on-LAN doesn't work over Wi-Fi.
2. Open **App → Sleep and waking**. It shows the network address to wake (the MAC address, like `3C:07:54:12:34:56`) with a copy button.
3. Click **Turn on Wake-on-LAN** and accept the Windows prompt. This lets the network adapter wake the computer when it receives a Wake-on-LAN packet, and only then, so ordinary network traffic doesn't wake it. Nobody playing is disconnected.
4. Enter the MAC address in your IP KVM's Wake-on-LAN settings.
5. Test it once: click **Sleep**, wait a minute, then send Wake-on-LAN from the KVM.

The app only uses sleep for now. Hibernation is turned off in this version, because most computers can't be woken over the network from it. Windows can still switch a sleeping computer to hibernation by itself after a while: in **Control Panel → Power Options → Change plan settings → Change advanced power settings → Sleep → Hibernate after**, choose **Never**, or Wake-on-LAN stops working once that happens. The power button always works too.

**App → Sleep and waking → Sleep when nobody is playing any game** puts the computer to sleep automatically after a set time without players, but never while someone is using its keyboard or mouse (including through an IP KVM).

## Stats

Each game's **Stats** page shows that game server's own CPU and memory use next to the whole computer's, plus GPU, network and players over time. **Show as table** lists the same numbers as a table. **Usage by number of players** averages the readings for each player count and estimates the cost of each extra player, including what a full server of 10 would need.

The dedicated server runs without graphics, so GPU usage stays low; that's normal. GPU readings need a reasonably recent graphics driver (WDDM 2.0 or later). If the GPU tile says "not available", the driver is too old to report it.

## Valheim: player records

Each game keeps its own players and records, and the Overview shows who's online in every game. Valheim's **Players** page has a **Records** card for today, this week or all time:

![Records](docs/screenshots/records.png)

- **Died the most**, and **Dies the most often**: the fewest minutes played per death, for players with at least two deaths and half an hour played.
- **Longest life**: the most time in the game without dying. A life carries on when a player leaves and comes back.
- **Quickest death**: the shortest time from arriving or respawning to dying.
- **Most time played**, **Longest session**, **Most days played** and **First to arrive** (first on the server on the most days).
- **Night owl** and **Early bird**: the latest anyone stayed on at night, and the earliest anyone arrived in the morning.
- A table lists each player's deaths, how often they die, their longest life and their time played.

The records come from the server's log, which shows who joins, leaves and dies. Crafting, eating, damage and arrow hits happen in each player's own game, so the server never hears about them and they can't be counted.

The joins, leaves and deaths are kept in `records.json`, so the records outlast the server logs (the app keeps the newest 30). The first time this version runs, it reads the logs that are still there.

## App updates

Every change to this project that passes its tests on GitHub becomes a new [release](../../releases) (Build 14, Build 15 and so on), and the app installs it by itself:

- A couple of minutes after it starts, and then every hour, the app checks for a newer build. It downloads it, checks it against the release's SHA-256 checksum, and restarts into it once no job (such as a backup or starting a server) and no world upload is in progress.
- Games keep running while the app restarts, so nobody playing is disconnected. (One exception: Terraria's Windows server can only be stopped from its own console, which an app restart would take away, so an automatic update waits until Terraria has stopped. Terraria stops by itself after an hour with nobody on. A manual update warns you first.) The panel window reconnects by itself a few seconds later, and the Home page's activity list says what changed.
- Before it restarts, the app makes sure each running game's world has a backup from the last hour (or from after its last save), and makes one if not. If that backup can't be made, the update waits and the activity list says why.
- If a new build doesn't start, the app puts the previous version back by itself, says so on the Overview page, and won't install that build by itself again. The previous version also stays next to the app as `ValheimEasyServer.exe.old` until the next update.
- **App → App settings** shows which build you have, with **Check now** and **Update now**. Turn off **Update this app automatically** to update only when you click **Update now**.
- A copy from before automatic updates existed (its Settings page has no **App updates** section) doesn't update itself. Replace it once: right-click the shield icon and click **Close app (server keeps running)** (or **Quit**, in newer copies), put the `ValheimEasyServer.exe` from the [newest release](../../releases/latest) in its place, and double-click it. It takes over the running game.
- Updates only come from this project's GitHub releases, so whoever can change the project decides what runs on the server computer.

## Troubleshooting

| Problem | What to do |
|---|---|
| Friends see "Incompatible version" or an out-of-date message | Everyone (and the server) needs the same version of the game. The app updates a game's server before each start, so restart the game; friends update their game (in Steam for Valheim). |
| Friends outside your home can't connect | Open the game's **Home** page: the **How friends join** card says whether the app could open the router ports, and shows the steps for your router if not. Click **Allow through Windows Firewall** under **Setup on this computer**. For Valheim you can also use the crossplay join code, or forward UDP 2456–2457 to the server computer. |
| "Valheim rejected the server password" | The password can't be part of the server name, the world name or the world's seed. Pick another in Settings. |
| A game stopped unexpectedly | The game's Home page offers **See what happened**, and the **Log** page shows the server's own output. With **Restart the server if it crashes** on, it restarts itself. It gives up after 3 crashes in 15 minutes. |
| A world doesn't load | Restore a backup from the world's **Backups**. |
| The panel window doesn't open | Click the shield icon next to the clock, or double-click `ValheimEasyServer.exe` again. |
| A dropped world isn't found | Drop the world's own folder (the one with `_main` files inside), its `.fwl` and `.db` files, or a zip of either. A zip inside a zip doesn't work. |
| Windows Security blocks or removes the app | Antivirus tools sometimes raise a false alarm for new programs that aren't signed. Allow it under *Windows Security → Virus & threat protection → Protection history*. |
| Shutting down or restarting Windows | Stop the games first (**Stop all games** in the tray menu, or use Sleep), so the worlds are saved. Windows doesn't give a server time to save when it shuts down. |
| Wake-on-LAN doesn't wake the computer | Check that **App → Sleep and waking** says the network adapter may wake the computer, that the KVM uses the MAC address shown there, and that the computer is on a cable, not Wi-Fi. If it still won't wake, make sure Windows doesn't hibernate it after a while (see [Sleep and waking up](#sleep-and-waking-up)), and restart the computer once. |
| No join code appears | The **How friends join** card says why. If crossplay can't start, Windows couldn't load Valheim's crossplay part (`Party.dll`, "DllNotFoundException: Party" in the log). Install Microsoft's Visual C++ Redistributable (x64), from [aka.ms/vc14/vc_redist.x64.exe](https://aka.ms/vc14/vc_redist.x64.exe), and restart the server. If that doesn't help, turn **Crossplay** off in Settings: friends then join by address, with UDP 2456–2457 forwarded to the server computer, and the Discord post gives the address instead of a code. |
| The join code doesn't appear in Discord | The **How friends join** card says why. Under **App → Discord**, click **Send a test**. If Discord says the link doesn't work, the webhook was deleted: make a new one and paste its link. |
| A game's Discord command doesn't wake the computer | Under **App → Discord → Start games from Discord**, click **Check again**: it says whether the waker on the JetKVM is running and in Discord. Then check that the JetKVM's own Wake-on-LAN button wakes the computer (see the row above). |
| The computer wakes up, but the game doesn't start | Allow the app through Windows Firewall (under **Setup on this computer**), so it hears the wake signal. If the computer was short of memory, the game doesn't start: the bot says so and lists what is running. |
| A game's command doesn't show up in Discord | Only starred games have a command: star the game. Add the bot to the Discord server with the link under **App → Discord → Start games from Discord**. A command only works in that game's channel. |
| "The JetKVM didn't let the app in" | On the JetKVM's page, under **Settings → Advanced**, check that **Developer Mode** is on, and paste the app's key into **SSH Public Key** again. Use the JetKVM's local address, not the cloud site. |
| "The JetKVM doesn't identify itself the way it did before" | That's expected after the JetKVM is reset or its system is updated: click **Trust it and install again**. If neither happened, check the JetKVM's address: another device may have it. |
| macOS won't open the app | It isn't signed by Apple. Right-click it and choose **Open** (macOS 12 to 14), or click **Open Anyway** in **System Settings → Privacy & Security** (macOS 15 and newer). See [The Mac version](#the-mac-version). |
| `/cmnd sleep` or a Discord command does nothing on the Mac (the bot says "No answer from the server computer") | After an update, macOS asks "Do you want the application to accept incoming network connections?". Click **Allow** on the Mac's screen (through the KVM). If you clicked **Deny**, go to **System Settings → Network → Firewall → Options** and set the app to **Allow incoming connections**. |
| The Mac doesn't wake from sleep with Wake-on-LAN | Check that **App → Sleep and waking** says **Wake for network access** is on, that the KVM uses the MAC address shown there, and that the Mac is on a cable, not Wi-Fi. |
| The app doesn't update itself | **App → App settings** says why. The computer needs internet access to github.com, and the app's folder must be one it can write to, like `C:\Game Server` (not Program Files). A copy without **App updates** in Settings needs replacing once (see [App updates](#app-updates)). |
| The app doesn't open after an update | It normally puts the previous version back by itself. If not, delete `ValheimEasyServer.exe`, rename `ValheimEasyServer.exe.old` to `ValheimEasyServer.exe`, and double-click it. |
| Mods (BepInEx) for Valheim | Install them into the server folder (**App → App settings → Folders and closing**); the app starts the server the same way. Use **Repair server files** to undo. |

The app's own log is in `logs\app.log` inside its folder, and each game's logs are next to it.

## Security

- **Only the server computer can use the control panel.** It only answers on that computer (127.0.0.1) and turns away anything other websites open in a browser there could send, including links that try to open the panel. Anyone who can use the computer's screen and keyboard, for example through the IP KVM, can use the panel, so keep the KVM's own login safe.
- **Players can't reach the panel or the computer.** The server's log contains things players choose, such as their character's name and their game's version. The app only ever reads those as what they are, so a player can't make the panel or Discord show a fake join code. Anyone can give their character any name, so before making someone an admin or banning them, the panel shows which account it is.
- **Use a strong server password.** The password field's **New** button makes one like `raven-fjord-4821`. Someone who keeps trying to join can guess a short one.
- **Worlds and mods you add are checked.** Their files can only go into their own folders, and the app refuses ones too big to be what they claim.
- **Updates come only from this project.** The app checks the repository by its permanent number, and only downloads that release's own files, over HTTPS. Each download must match its SHA-256 checksum. Releases are built by GitHub Actions, with every action pinned to an exact version and a check for known vulnerabilities. Whoever can push to this repository decides what installed copies run, so protect the GitHub account with two-factor authentication and don't give anyone else write access.
- **Mods run inside the server.** They come from Thunderstore and are kept up to date, so a mod author losing control of their account would affect your server. Only turn on mods you want.
- **Admin rights.** Allowing the server through the firewall and turning on Wake-on-LAN show a Windows PowerShell admin prompt. The commands go to Windows directly, never through a file another program could change.
- **Starting from Discord.** A game's command can only wake the computer and start that game. The app hears the wake signal only from your own network, and starts the server once for each request. The bot token is the bot's password: on the server computer it's kept in the Mac's Keychain, or on Windows encrypted so only your Windows account can read it (`secrets.dat`), and in the waker's settings on the JetKVM, which only the JetKVM's administrator can read. The Discord webhook links, the app's JetKVM key and the secret /cmnd sleep is signed with are kept the same way. (Where that can't be used, they stay in the app's files, as before. For the first day they're in both places, so going back to an older version still finds them.) If it gets out, click **Reset Token** in the Discord Developer Portal and install again with the new one.
- **The JetKVM's Developer Mode** lets whoever has the app's key log in to the JetKVM. Only the app has it (in the Mac's Keychain, or encrypted for your Windows account), and the app checks the JetKVM is the same one each time. To undo it all, click **Turn off** under **App → Discord → Start games from Discord** (which takes the waker off the JetKVM), turn off Developer Mode on the JetKVM, and remove the bot from your Discord server.

## How it works

`ValheimEasyServer.exe` is a single program with no installer and nothing else to download. It:

- runs each game's server hidden in the background with the settings from the panel (below, Valheim's `valheim_server.exe` as the example). Each game has its own adapter in `internal/games`, so the app does everything the same way for every game: install, start, stop, worlds, players, ports. To stop a server, it sends Ctrl+C to the server's hidden console, which is how Valheim expects to be stopped, so the world is saved;
- reads the server's log to see when it's open for players (once the world is loaded, Valheim says "Opened Steam server", or "Opened PlayFab server" with crossplay), who joins, leaves and dies, the join code, saves and errors, and keeps the joins, leaves and deaths in `records.json` for the player records;
- installs and updates the server with Valve's SteamCMD (`app_update 896660`);
- understands both Valheim world formats: 1.0 world folders (`_main.N.fwl2`, `.db2`, `.chunk` files) and the older `.fwl` + `.db` pairs;
- serves the control panel from inside the app to this computer only (127.0.0.1) and opens it in a Microsoft Edge app window. It turns away requests that other websites open in a browser could make: it checks the address the browser used, the browser's own "which site is asking" header, and an anti-forgery header on every change;
- posts in Discord, when that's turned on, by sending each message to the channel's webhook link;
- makes the mods code by uploading a mod manager profile (a zip with r2modman's `export.r2x` list of the world's mods and versions, nothing else) to Thunderstore's `legacyprofile/create` API, as r2modman's "Export profile as code" does; the codes it made are in `modscodes.json`;
- opens the router ports a game needs through UPnP, NAT-PMP or PCP, and renews them while the game runs;
- starts a game from Discord with a small program it carries for the JetKVM's ARM processor (`valheim-waker`, built from `cmd/valheim-waker`; its name is unchanged). It copies it to the JetKVM over SSH with its own key, into `/userdata/valheim-waker`, with a start script in `/userdata/init.d`. The waker stays connected to Discord as your bot. For a game's command, it sends Wake-on-LAN packets to the computer's network adapter for a few minutes, each request with its own random tag, and asks the server whether it's up (a Steam query on the game port + 1). The app listens for those packets on UDP port 9 and starts that game once per tag (for /cmnd wake, the packet names no game but "the last one", and the app picks it); a /cmnd sleep request is a separate signed packet, not a magic packet, that the app acts on once and answers with a signed packet sent back to the waker, so the bot's reply can say how it went;
- updates itself from this project's GitHub releases (see [Security](#security)). It checks the download's SHA-256 checksum, renames the running program to `ValheimEasyServer.exe.old` (Windows allows renaming a running program), puts the new one in its place and starts it on the same port. If the new one's panel doesn't answer within a minute, the old one goes back;
- reads CPU, GPU, memory and network usage from Windows' performance counters, the same source Task Manager uses;
- sleeps through Windows' own sleep call (hibernation, with `shutdown /h`, is turned off for now), and sets up Wake-on-LAN with `powercfg /deviceenablewake` and the network adapter's power settings (magic packet on, pattern wake off);
- on a Mac, runs Valheim's macOS server (`valheim_server/Valheim`, one program for Intel and Apple silicon) with Steam's client library from SteamCMD, and stops it with the same signal as Ctrl+C. It sleeps with `pmset sleepnow`, keeps the Mac awake with `caffeinate`, turns on Wake for network access with `pmset -a womp 1`, starts at login with a launch agent, and reads usage with `top`, `vm_stat` and `netstat`. Mods are loaded with its own build of UnityDoorstop, which the server allows (it's built to take mods).

Its folder holds `settings.json`, `jetkvm.json` (once the JetKVM is set up), `secrets.dat` (on Windows: the Discord links and token and the JetKVM key, encrypted for your Windows account; on a Mac they're in the Keychain), `server\` (the Valheim server), `saves\worlds_local\` (worlds), `saves\adminlist.txt` and the other player lists, `backups\`, `logs\` and `steamcmd\`. Copied to another computer, the folder doesn't take those secrets along: paste the Discord links and the bot token again there, and the JetKVM's new key into its Developer Mode.

## Building from source

You need [Go](https://go.dev/dl/) 1.27 or newer.

```sh
go test ./...
GOOS=windows GOARCH=amd64 go build -ldflags "-H=windowsgui" -o ValheimEasyServer.exe .
```

For the program icon, run `go run github.com/tc-hib/go-winres@v0.3.3 make --in winres/winres.json --arch amd64` before building. GitHub Actions does all of this on every push: it runs the tests on Linux and Windows, including stopping a server with Ctrl+C on real Windows, and publishes the `.exe`. Each build of the main branch that passes becomes a release tagged `build-N`, built with `-X main.build=N`; installed copies update themselves to it. A copy built without a build number doesn't update itself.

To try the app without a real Valheim server, use the stand-in server in `cmd/fakevalheim`. It writes Valheim-style logs and world folders and simulates players (`cmd/fakeserver` stands in for the other games, and is what the tests use):

```sh
go build -o fakevalheim ./cmd/fakevalheim
FAKE_VALHEIM_SIM=1 go run . --data ./dev-data --dev-fake-server ./fakevalheim
```
