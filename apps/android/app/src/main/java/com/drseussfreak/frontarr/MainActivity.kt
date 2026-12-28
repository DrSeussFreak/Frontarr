package com.drseussfreak.frontarr

import org.json.JSONArray
import androidx.compose.runtime.saveable.rememberSaveable
import android.content.Intent
import android.content.res.Configuration
import android.net.Uri
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.*
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.selection.selectable
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.composed
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import coil.Coil
import coil.ImageLoader
import coil.disk.DiskCache
import coil.intercept.Interceptor
import coil.memory.MemoryCache
import coil.request.ImageResult
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import org.json.JSONObject

class MainActivity : ComponentActivity() {
    var leaving: (() -> Unit)? = null
    var hidden: (() -> Unit)? = null
    var small by mutableStateOf(false)
    val isTv get() = Tv.on
    /** Keyboard shortcuts and game controllers, before the page sees the key. */
    override fun dispatchKeyEvent(e: android.view.KeyEvent): Boolean {
        val k = Keys.before(this, e) ?: return true
        if (k === e) return super.dispatchKeyEvent(e)
        // A controller's button that stands for one of the remote's. It ends here: Android would otherwise try its own idea of the button.
        if (k.keyCode == android.view.KeyEvent.KEYCODE_BACK) { if (k.action == android.view.KeyEvent.ACTION_UP && !k.isCanceled) onBackPressedDispatcher.onBackPressed() }
        else super.dispatchKeyEvent(k)
        return true
    }
    override fun onStart() { super.onStart(); Lock.look(); Together.front = true; Live.front = true }
    override fun onResume() { super.onResume(); tvRows(); News.schedule(this); Api.refreshSettings(); Downloads.check(); Api.scope.launch { Downloads.send() }; Tracked.soon() }
    override fun onCreate(b: Bundle?) {
        super.onCreate(b)
        enableEdgeToEdge()
        Api.open(this)
        Kept.open(this)
        Downloads.open(this)
        Lock.attach(this, b != null)
        WhatsNew.attach(this)
        // To try the TV layout on a phone: adb shell am start … --ez tv true
        tvFrom(intent)
        // To try a copy of the server: adb shell am start … --es server http://…
        if (applicationInfo.flags and android.content.pm.ApplicationInfo.FLAG_DEBUGGABLE != 0) intent.getStringExtra("server")?.let { Api.connectTo(it) }
        // Pictures that stay: kept by picture path, not by address, so moving
        // between home and away loads nothing again; 1 GB on the phone.
        Coil.setImageLoader(ImageLoader.Builder(this).okHttpClient { Api.http }.crossfade(true)
            .memoryCache { MemoryCache.Builder(this).maxSizePercent(0.25).build() }
            .diskCache { DiskCache.Builder().directory(cacheDir.resolve("pictures")).maxSizeBytes(1L shl 30).build() }
            .components {
                add(object : Interceptor {
                    override suspend fun intercept(chain: Interceptor.Chain): ImageResult {
                        val r = chain.request
                        val at = (r.data as? String)?.indexOf("/img?") ?: -1
                        if (at < 0 || r.diskCacheKey != null) return chain.proceed(r)
                        val k = (r.data as String).substring(at)
                        return chain.proceed(r.newBuilder().diskCacheKey(k).memoryCacheKey(k).build())
                    }
                })
            }.build())
        Sound.connect(this)
        Cast.open(this, isTv)
        setContent { Frontarr() }
        noticeFrom(intent)
        Together.start(this)
        if (b == null) Door.from(intent)
        if (Api.server.isNotEmpty()) Api.scope.launch { reload() }
    }
    override fun onNewIntent(i: Intent) { super.onNewIntent(i); noticeFrom(i); tvFrom(i); Door.from(i) }
    private fun tvFrom(i: Intent) { Tv.look(this, applicationInfo.flags and android.content.pm.ApplicationInfo.FLAG_DEBUGGABLE != 0 && (Tv.on || i.getBooleanExtra("tv", false))); Tv.from(i) }
    /** The TV's home screen follows what was watched. */
    private fun tvRows() { if (Tv.on) Api.scope.launch(kotlinx.coroutines.Dispatchers.IO) { runCatching { TvRows.sync(applicationContext) } } }
    /** A tap on a BackTrackarr notice opens it. */
    private fun noticeFrom(i: Intent?) { i?.getLongExtra("notice", 0L)?.takeIf { it > 0 }?.let { Center.openNotice = it; i.removeExtra("notice") } }
    override fun onUserInteraction() { super.onUserInteraction(); Idle.run = 0; Lock.used() }
    override fun onUserLeaveHint() { super.onUserLeaveHint(); leaving?.invoke() }
    override fun onPictureInPictureModeChanged(on: Boolean, c: Configuration) { super.onPictureInPictureModeChanged(on, c); small = on }
    override fun onStop() { super.onStop(); Together.front = false; Live.front = false; hidden?.invoke(); tvRows() }
}

suspend fun reload() {
    Api.load(); Api.me?.optJSONObject("prefs")?.let { Api.settings = it }
    // The phone's own copy (Kept.kt): kept up while the server answers, forgotten when signed out.
    if (!Api.onCopy && Api.problem == null) Api.me?.let { m -> if (!m.optBoolean("signedIn")) Kept.wipe() else if (!m.optBoolean("locked")) Kept.signedIn(m, Api.menu) }
    if (Downloads.opened && Api.me?.optBoolean("signedIn") == true) Api.scope.launch { Downloads.send() }
}

sealed interface Page
data class Top(val place: String) : Page
data class Title(val key: String, val name: String) : Page
data class ListPage(val id: Int, val name: String) : Page
data class Album(val key: String, val name: String) : Page
data class Book(val id: String, val name: String) : Page
data class BookSeries(val library: String, val id: String, val name: String) : Page
data class FolderPage(val library: String, val key: String, val name: String) : Page

class Nav {
    val stack = mutableStateListOf<Page>(Top("home"))
    var play by mutableStateOf<Play?>(null)
    fun open(p: Page) { stack += p }
    fun top(id: String) { stack.clear(); stack += Top(id) }
    fun back() { if (stack.size > 1) stack.removeAt(stack.lastIndex) else if (stack.last() != Top("home")) top("home") }
    fun play(c: Card, over: Boolean = false, from: Int = 0) { start(Play(c.key, if (over) 0 else c.offset, fresh = over, from = from)) }
    /** On the Chromecast when one is in use; live TV and downloads kept only here stay on this screen. */
    fun start(p: Play) { Sound.controller?.pause(); if (Cast.on && p.channel == null) Cast.start(p) else play = p }
    /** Plays a list in order, film or music. */
    fun all(l: List<Card>) {
        if (l.firstOrNull()?.type == "track") return Sound.play(l)
        val v = l.filter { it.type == "movie" || it.type == "episode" }
        if (v.isEmpty()) Api.notice = "There’s nothing to play here. Open a title to play it." else start(Play(v[0].key, v[0].offset, v.drop(1)))
    }
}
val LocalNav = staticCompositionLocalOf { Nav() }
val LocalWide = compositionLocalOf { false }

class Theme(val name: String, val group: String, val bg: Long, val panel: Long, val line: Long, val text: Long, val dim: Long, val accent: Long, val side: Long = panel, val font: String = "") { val light get() = group == "Light" }
val plum = Theme("Plum", "Dark", 0xff17121f, 0xff231c2e, 0xff3a3048, 0xfff4eef8, 0xffb0a4be, 0xffa9c7ff)
/** The list comes from the server, so new themes need no new app. */
var themes by mutableStateOf(mapOf("plum" to plum))
fun readThemes(l: JSONArray) {
    fun JSONObject.c(k: String) = getString(k).drop(1).toLong(16) or 0xff000000
    val m = LinkedHashMap<String, Theme>(); l.objects().forEach { m[it.getString("id")] = Theme(it.getString("name"), it.getString("group"), it.c("bg"), it.c("panel"), it.c("line"), it.c("text"), it.c("dim"), it.c("accent")) }
    if (m.isNotEmpty()) themes = m
}

@Composable
fun Frontarr() {
    val t = themeInUse(androidx.compose.foundation.isSystemInDarkTheme())
    val accent = (if (OwnThemes.draft != null || OwnThemes.usingLight(androidx.compose.foundation.isSystemInDarkTheme())) "" else Api.settings.s("accent")).let { if (it.length == 7) runCatching { Color(android.graphics.Color.parseColor(it)) }.getOrNull() else null } ?: Color(t.accent)
    val bg = Color(t.bg); val panel = Color(t.panel); val text = Color(t.text)
    val base = if (t.light) lightColorScheme() else darkColorScheme()
    val c = base.copy(primary = accent, onPrimary = if (t.light) Color.White else Color(0xff10131a), background = bg, surface = bg, onBackground = text, onSurface = text, surfaceVariant = panel, onSurfaceVariant = Color(t.dim), secondaryContainer = accent.copy(alpha = 0.22f), onSecondaryContainer = text,
        surfaceContainer = panel, surfaceContainerLow = panel, surfaceContainerHigh = panel, surfaceContainerHighest = panel, surfaceContainerLowest = bg, outline = text.copy(alpha = 0.45f), outlineVariant = Color(t.line))
    MaterialTheme(c, typography = OwnThemes.letters(t.font)) {
        Surface(Modifier.fillMaxSize(), color = bg) {
            val nav = remember { Nav() }
            LaunchedEffect(nav) { Together.open = { nav.start(it) } }
            LaunchedEffect(Center.openNotice) { if (Center.openNotice > 0 && nav.stack.lastOrNull() != Top("notices")) nav.top("notices") }
            CompositionLocalProvider(LocalNav provides nav) {
                val me = Api.me; val problem = Api.problem
                // Past the address, the sign-in, the lock and who is watching.
                val inside = Api.server.isNotEmpty() && !Api.moving && !Lock.forgetting && !Lock.shut && me?.optBoolean("signedIn") == true && !Api.adding && (!Api.device.optBoolean("pick") || Api.opened)
                val activity = androidx.compose.ui.platform.LocalContext.current as? MainActivity
                // What was playing stops, and the list of recent apps shows no picture of it.
                LaunchedEffect(Lock.shut) { if (Lock.shut) { nav.play = null; Api.who = false; Api.refreshing = false; Api.freshening = false; Lock.settings = false } }
                // The server's live events are listened to while someone is in (Live.kt).
                LaunchedEffect(Lock.shut, me, problem, Api.onCopy) { Live.sync() }
                LaunchedEffect(Lock.kept != null) { if (android.os.Build.VERSION.SDK_INT >= 33) activity?.setRecentsScreenshotEnabled(Lock.kept == null) }
                when {
                    Api.server.isEmpty() || Api.moving -> AddressPage()
                    Lock.forgetting && me != null -> SignInPage(reset = true)
                    Lock.shut && Api.adding && me != null -> SignInPage(adding = true)
                    // First who is watching, so nobody meets the PIN of someone else.
                    Lock.shut && (if (me != null) !Api.device.optBoolean("pick") || Api.opened else problem != null) -> LockPage()
                    // No connection: what the phone kept is shown (Kept.kt), downloads among it.
                    problem != null && me == null && Kept.ready -> { LaunchedEffect(Unit) { Api.enterCopy() }; Waiting() }
                    // No copy either: what is downloaded can still be watched.
                    problem != null && me == null && Downloads.items.isNotEmpty() -> OfflinePage(problem)
                    problem != null && me == null -> Trouble(problem, "Change addresses", { Api.moving = true }) { Api.scope.launch { reload() } }
                    me == null -> Waiting()
                    !me.optBoolean("signedIn") -> SignInPage()
                    Api.adding -> SignInPage(adding = true)
                    Api.device.optBoolean("pick") && !Api.opened -> WhoPage()
                    else -> { LaunchedEffect(Door.wish) { if (Door.wish != null) Api.scope.launch { Door.answer(nav) } }; Shell(nav); nav.play?.let { p -> Surface(Modifier.fillMaxSize(), color = Color.Black) { VideoPage(p) { nav.play = null } } } }
                }
                // What's new: once after an update, only when someone is in, and never over a film.
                if (WhatsNew.open && inside && nav.play == null) WhatsNewCard()
                if (Lock.settings) LockSettings { Lock.settings = false }
                if (Keys.help) KeysHelp { Keys.help = false }
                if (Api.who) WhoIsWatching { Api.who = false }
                if (Api.refreshing) RefreshLibraries { Api.refreshing = false }
                if (Api.freshening) RefreshFrontarr { Api.freshening = false }
                Api.notice?.let { n -> AlertDialog({ Api.notice = null }, { TextButton({ Api.notice = null }, Modifier.focusRing()) { Text("OK") } }, text = { Text(n) }) }
                Lock.question?.let { LockQuestion(it) }
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun Shell(nav: Nav) {
    SideEffect { Live.playing = nav.play != null }
    BackHandler(nav.stack.size > 1 || nav.stack.last() != Top("home")) { nav.back() }
    var showQueue by remember { mutableStateOf(false) }
    val drawer = rememberDrawerState(DrawerValue.Closed); val scope = rememberCoroutineScope()
    var editingSide by remember { mutableStateOf(false) }
    // A key asked for a page, or the TV's home screen for a title.
    LaunchedEffect(Keys.go) { Keys.go?.let { nav.top(it); Keys.go = null } }
    LaunchedEffect(Tv.open) { Tv.open?.let { if (it.play) nav.start(Play(it.key, it.at)) else nav.open(Title(it.key, it.name)); Tv.open = null } }
    val here = (nav.stack.first() as? Top)?.place ?: "home"
    val current = remember { androidx.compose.ui.focus.FocusRequester() }
    BoxWithConstraints(Modifier.fillMaxSize().tvEdges()) {
        val wide = maxWidth >= 700.dp
        val menu: @Composable () -> Unit = {
            val lay = menuLayout(); val by = places().associateBy { it.id }
            // One entry of the menu: the page you are on is marked.
            val entry: @Composable (Place) -> Unit = { p -> val on = p.id == here
                Text(p.title, Modifier.fillMaxWidth().then(if (on) Modifier.focusRequester(current) else Modifier).focusRing().clip(MaterialTheme.shapes.medium).background(if (on) MaterialTheme.colorScheme.secondaryContainer else Color.Transparent).selectable(on, role = Role.Tab) { nav.top(p.id); scope.launch { drawer.close() } }.padding(14.dp, 13.dp), fontWeight = if (on) FontWeight.Bold else FontWeight.Normal, maxLines = 1, overflow = TextOverflow.Ellipsis) }
            Column(Modifier.width(if (editingSide) 320.dp else 220.dp).fillMaxHeight().keepPlace(current).windowInsetsPadding(WindowInsets.systemBars.only(WindowInsetsSides.Vertical + WindowInsetsSides.Start))) {
                LazyColumn(Modifier.weight(1f), contentPadding = PaddingValues(10.dp), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                    item { Text("Frontarr", Modifier.padding(14.dp, 10.dp), style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold) }
                    // Which way in: home, away, or no server (Way.kt).
                    item { WaySign(Modifier.padding(start = 14.dp, bottom = 8.dp)) }
                    if (editingSide) { item { SideEditor { editingSide = false } }; return@LazyColumn }
                    items(lay.top.mapNotNull { by[it] }, key = { it.id }) { entry(it) }
                    // The groups (MenuGroups): a small heading that folds what is under it. A folded group still says the page you are on is in it.
                    lay.groups.forEach { g ->
                        if (g.single) { item(key = "one:" + g.id) { Column(Modifier.padding(top = 8.dp)) { g.items.mapNotNull { by[it] }.forEach { entry(it) } } }; return@forEach }
                        item(key = "group:" + g.id) { val inside = g.shut && here in g.items; val name = Tr.of(g.title)
                            Text((if (g.shut) "▸  " else "▾  ") + name.uppercase(), Modifier.fillMaxWidth().padding(top = 8.dp).focusRing().clip(MaterialTheme.shapes.medium).selectable(false, role = Role.Button) { menuFold(g.id) }.padding(14.dp, 10.dp)
                                .semantics { heading(); contentDescription = name; stateDescription = Tr.of(if (g.shut) "Folded" else "Open") }, style = MaterialTheme.typography.labelMedium, fontWeight = FontWeight.Bold, color = if (inside) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant) }
                        if (!g.shut) items(g.items.mapNotNull { by[it] }, key = { it.id }) { entry(it) }
                    }
                    item { HorizontalDivider(Modifier.padding(10.dp, 6.dp)) }
                    item { Text("✎ Edit menu", Modifier.fillMaxWidth().focusRing().clip(MaterialTheme.shapes.medium).selectable(false, role = Role.Button) { editingSide = true }.padding(14.dp, 13.dp), maxLines = 1, color = MaterialTheme.colorScheme.onSurfaceVariant) }
                    // The same as pulling a page down, for a keyboard, a remote, a switch or a screen reader.
                    item { Text("↻ Refresh", Modifier.fillMaxWidth().focusRing().clip(MaterialTheme.shapes.medium).selectable(false, role = Role.Button) { Api.refresh(); scope.launch { drawer.close() } }.padding(14.dp, 13.dp).semantics { contentDescription = Tr.of("Refresh this page") }, maxLines = 1) }
                    item { Text("⟳ Refresh Frontarr", Modifier.fillMaxWidth().focusRing().clip(MaterialTheme.shapes.medium).selectable(false, role = Role.Button) { Api.freshening = true; scope.launch { drawer.close() } }.padding(14.dp, 13.dp), maxLines = 1) }
                    if (Api.me?.optBoolean("owner") == true) item { Text("⟳ Scan Plex libraries", Modifier.fillMaxWidth().focusRing().clip(MaterialTheme.shapes.medium).selectable(false, role = Role.Button) { Api.refreshing = true; scope.launch { drawer.close() } }.padding(14.dp, 13.dp), maxLines = 1) }
                }
                // Settings is always the last thing in the menu, whatever is scrolled.
                if (!editingSide) by["settings"]?.let { HorizontalDivider(); Box(Modifier.padding(10.dp, 4.dp)) { entry(it) } }
                // The way out of Edit menu is under the list, not in it: it is there however far the list is scrolled.
                else { HorizontalDivider(); Button({ editingSide = false }, Modifier.fillMaxWidth().padding(10.dp, 6.dp).focusRing()) { Text("Done") } }
            }
        }
        val main: @Composable () -> Unit = {
            Column(Modifier.fillMaxSize().windowInsetsPadding(WindowInsets.safeDrawing)) {
                val page = nav.stack.last()
                Row(Modifier.fillMaxWidth().padding(horizontal = 8.dp).heightIn(min = 52.dp), verticalAlignment = Alignment.CenterVertically) {
                    if (nav.stack.size > 1) TextButton({ nav.back() }, Modifier.focusRing()) { Text("Back") } else if (!wide) TextButton({ scope.launch { drawer.open() } }, Modifier.focusRing()) { Text("Menu") }
                    val name = when (page) { is Top -> allPlaces().firstOrNull { it.id == page.place }?.title ?: "Home"; is Title -> page.name; is ListPage -> page.name; is Album -> page.name; is FolderPage -> page.name; is Book -> page.name; is BookSeries -> page.name }
                    Name(if (page is Top) Tr.of(name) else name, Modifier.weight(1f).padding(horizontal = 8.dp).semantics { heading(); customActions = listOf(androidx.compose.ui.semantics.CustomAccessibilityAction(Tr.of("Refresh")) { Api.refresh(); true }) }, style = MaterialTheme.typography.titleLarge, maxLines = 1)
                    // On a phone the menu is shut most of the time: anything but home is said here too.
                    Way.of(Api.server, Api.home, Api.away, Api.noServer).let { w -> if (w != Way.HOME && !wide) WaySign(Modifier.padding(end = 6.dp), w) }
                    CastButton()
                    // The account button, on every page.
                    val mine = Api.me?.s("name") ?: ""
                    Box(Modifier.focusRing().clip(MaterialTheme.shapes.medium).clickable(onClickLabel = "Accounts", role = Role.Button) { Api.who = true }.padding(6.dp).semantics(mergeDescendants = true) { contentDescription = "Accounts: " + Api.person(mine) }) {
                        Face(mine, Api.device.list("accounts").firstOrNull { it.optBoolean("on") }?.s("thumb") ?: "", 34.dp)
                    }
                }
                // No server: said once, quietly, above whatever page is open.
                if (Api.onCopy) { val c = androidx.compose.ui.platform.LocalContext.current; val at = Kept.whenKept(c)
                    Dim(if (at.isEmpty()) "Offline. This is what the phone kept." else "Offline. This is what the phone kept, as it was $at.", Modifier.padding(16.dp, 0.dp, 16.dp, 4.dp), lines = 2)
                    // What was changed here meanwhile is kept, and goes to the server when it answers.
                    if (Kept.waiting > 0) Dim(if (Kept.waiting == 1) "One change waits for the server." else "${Kept.waiting} changes wait for the server.", Modifier.padding(16.dp, 0.dp, 16.dp, 4.dp), lines = 2) }
                // A pull-down that had no server to ask: said once, quietly, and gone again.
                Api.hint?.let { h -> LaunchedEffect(h) { delay(6000); Api.hint = null }
                    Dim(h, Modifier.padding(16.dp, 0.dp, 16.dp, 4.dp).semantics { liveRegion = androidx.compose.ui.semantics.LiveRegionMode.Polite }, lines = 2) }
                // Pulling any page down from its top asks the server for it again (Api.refresh).
                androidx.compose.material3.pulltorefresh.PullToRefreshBox(Api.pulling, { Api.refresh() }, Modifier.weight(1f)) {
                    val holder = rememberSaveableStateHolder()
                    CompositionLocalProvider(LocalWide provides wide) { holder.SaveableStateProvider(nav.stack.size.toString() + page) { key(page) { val spot = rememberSpot(); CompositionLocalProvider(LocalSpot provides spot) { Box(Modifier.fillMaxSize().tvStart(page, spot, nav.play != null)) { Content(page) } } } } }
                }
                CastBar()
                if (Sound.queue.isNotEmpty()) MiniPlayer { showQueue = true }
            }
        }
        if (wide) Row { Surface(color = Color(themeInUse(androidx.compose.foundation.isSystemInDarkTheme()).side)) { menu() }; main() }
        else ModalNavigationDrawer({ ModalDrawerSheet(Modifier.width(if (editingSide) 330.dp else 240.dp), drawerContainerColor = Color(themeInUse(androidx.compose.foundation.isSystemInDarkTheme()).side)) { menu() } }, drawerState = drawer) { main() }
    }
    if (showQueue) QueueSheet { showQueue = false }
}

@Composable
fun Content(page: Page) = when (page) {
    is Title -> DetailPage(page.key)
    is ListPage -> ListScreen(page.id)
    is Album -> PhotosPage("key" to page.key)
    is Book -> BookPage(page.id)
    is BookSeries -> BookSeriesPage(page.library, page.id)
    is FolderPage -> FoldersPage(page)
    is Top -> when (page.place) {
        "home" -> HomePage()
        "search" -> SearchPage()
        "live" -> GuidePage()
        "dvr" -> RecordingsPage()
        "watchlist", "smart", "fixed", "collection" -> ListsPage(page.place)
        "arr" -> Proved { ArrPage() }
        "apps" -> ArrListsPage()
        "checkup" -> CheckupPage()
        "activity" -> Proved { ActivityPage() }
        "libraries" -> Proved { LibrariesPage() }
        "hooks" -> Proved { HooksPage() }
        "year" -> YearPage()
        "reports" -> ReportsPage()
        "together" -> TogetherPage()
        "remote" -> RemotePage()
        "foryou" -> ForYouPage()
        "notices" -> NoticesPage()
        "requests" -> RequestsPage()
        "bt/history", "bt/calendar", "bt/year" -> BTPage("/" + page.place.removePrefix("bt/"))
        "settings" -> Proved { SettingsPage() }
        "downloads" -> DownloadsTabs()
        else -> if (page.place.startsWith("abs")) ShelfPage(page.place.removePrefix("abs")) else allPlaces().firstOrNull { it.id == page.place }?.list?.let { ListScreen(it) } ?: allPlaces().firstOrNull { it.id == page.place }?.library?.let { if (it.s("type") == "photo") PhotoLibrary(it) else LibraryPage(it) } ?: HomePage()
    }
}

// ---- small pieces every page uses ----

/** The name a screen reader says for a switch, box or slider whose words stand beside it. */
fun Modifier.named(name: String): Modifier = semantics { contentDescription = Tr.of(name) }

/** A clear outline around whatever a remote or keyboard is on. */
fun Modifier.focusRing(): Modifier = composed {
    var on by remember { mutableStateOf(false) }
    onFocusChanged { on = it.hasFocus }.border(if (Tv.on) 4.dp else 3.dp, if (on) MaterialTheme.colorScheme.primary else Color.Transparent, MaterialTheme.shapes.medium)
}

@Composable
fun Choice(label: String, options: List<Pair<String, String>>, value: String, color: Color = Color.Unspecified, modifier: Modifier = Modifier, show: Boolean = false, pick: (String) -> Unit) {
    var open by remember { mutableStateOf(false) }
    Box(modifier) {
        val now = options.firstOrNull { it.first == value }?.second ?: value
        if (show) OutlinedButton({ open = true }, Modifier.focusRing()) { Text(if (label.isEmpty()) now else "$label: $now", maxLines = 1, overflow = TextOverflow.Ellipsis) }
        else TextButton({ open = true }, Modifier.focusRing()) { Text(label, color = color) }
        DropdownMenu(open, { open = false }) { options.forEach { (k, t) -> DropdownMenuItem({ Text(if (k == value) "✓ $t" else t) }, { open = false; pick(k) }) } }
    }
}

@Composable fun Waiting() = Box(Modifier.fillMaxSize(), Alignment.Center) { CircularProgressIndicator() }
@Composable
fun Trouble(text: String, other: String? = null, act: () -> Unit = {}, again: () -> Unit) = Column(Modifier.fillMaxSize().padding(24.dp), Arrangement.spacedBy(14.dp, Alignment.CenterVertically), Alignment.CenterHorizontally) {
    Text(text, textAlign = TextAlign.Center); Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) { Button(again, Modifier.focusRing()) { Text("Try again") }; if (other != null) OutlinedButton(act, Modifier.focusRing()) { Text(other) } }
}
@Composable fun Empty(text: String) = Box(Modifier.fillMaxSize().padding(32.dp), Alignment.Center) { Text(text, textAlign = TextAlign.Center, color = MaterialTheme.colorScheme.onSurfaceVariant) }
@Composable fun Dim(text: String, modifier: Modifier = Modifier, lines: Int = Int.MAX_VALUE) = Text(text, modifier, MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodyMedium, maxLines = lines, overflow = TextOverflow.Ellipsis)
@Composable fun Head(text: String, modifier: Modifier = Modifier) = Text(text, modifier.semantics { heading() }, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)

/** Loads something, shows it, and offers another try when it fails. */
@Composable
fun <T> Loading(id: Any?, load: suspend () -> T, show: @Composable (T) -> Unit) {
    var value by remember { mutableStateOf<T?>(null) }
    var problem by remember { mutableStateOf<String?>(null) }
    var tries by remember { mutableIntStateOf(0) }
    LaunchedEffect(id, Api.changes, tries) {
        Api.loading.incrementAndGet()
        try { value = load(); problem = null } catch (e: java.io.IOException) { if ((e as? Failure)?.signedOut == true) reload() else if (value == null) problem = e.message }
        finally { Api.loading.decrementAndGet() }
    }
    val v = value; val p = problem
    if (v != null) show(v) else if (p != null) Trouble(p) { problem = null; tries++ } else Waiting()
}

@Composable
fun AddressPage() {
    val before = remember { Api.typed ?: (Api.home.removePrefix("http://") to Api.away) }
    var home by remember { mutableStateOf(before.first) }; var away by remember { mutableStateOf(before.second) }; var busy by remember { mutableStateOf(false) }
    fun full(t: String, way: String) = t.trim().trimEnd('/').let { if (it.isEmpty() || "://" in it) it else way + it }
    Column(Modifier.fillMaxSize().safeDrawingPadding().verticalScroll(rememberScrollState()).padding(24.dp), Arrangement.spacedBy(14.dp, Alignment.CenterVertically), Alignment.CenterHorizontally) {
        Text("Frontarr", style = MaterialTheme.typography.displaySmall, fontWeight = FontWeight.Bold)
        Text("Where is your Frontarr server? The home address is used whenever it answers, the away address everywhere else. One of them is enough.", textAlign = TextAlign.Center)
        OutlinedTextField(home, { home = it }, Modifier.widthIn(max = 420.dp).fillMaxWidth(), label = { Text("Home address") }, placeholder = { Text("192.168.1.20:8788") }, singleLine = true)
        OutlinedTextField(away, { away = it }, Modifier.widthIn(max = 420.dp).fillMaxWidth(), label = { Text("Away address") }, placeholder = { Text("https://frontarr.example.com") }, singleLine = true)
        Button({
            val h = full(home, "http://"); val a = full(away, "https://")
            if (a.isNotEmpty() && !a.startsWith("https://")) { Api.notice = "The away address has to start with https://, so nobody on the way can read your sign-in."; return@Button }
            busy = true; Api.typed = home to away
            Api.scope.launch {
                val p = Api.connect(h, a)
                // Plex's address was given: look for Frontarr on this network and put it in the box.
                val found = if (p != null && p.startsWith(Api.PLEX)) Api.findAny()?.removePrefix("http://") else null
                busy = false
                if (p == null) { Api.typed = null; Api.moving = false }
                else if (found != null) { home = found; Api.notice = "$p Frontarr was found on this network at $found: tap Connect." }
                else Api.notice = p
            }
        }, Modifier.focusRing(), enabled = (home.isNotBlank() || away.isNotBlank()) && !busy) { Text("Connect") }
        TextButton({
            busy = true
            Api.scope.launch { val a = Api.findAny(); busy = false; if (a != null) home = a.removePrefix("http://") else Api.notice = "No Frontarr was found on this network. Check that its server is running and that this device is on the same Wi-Fi." }
        }, Modifier.focusRing(), enabled = !busy) { Text(if (busy) "Looking…" else "Find it for me") }
        if (Api.moving && Api.server.isNotEmpty()) {
            val back = { Api.typed = null; Api.moving = false; if (Api.me == null) Api.scope.launch { reload() } }
            BackHandler(!busy) { back() }
            TextButton({ back() }, Modifier.focusRing(), enabled = !busy) { Text("Cancel") }
        }
    }
}

@Composable
fun SignInPage(adding: Boolean = false, reset: Boolean = false) {
    if (reset) BackHandler { Lock.forgetting = false }
    var code by rememberSaveable { mutableStateOf("") }; var id by rememberSaveable { mutableStateOf("") }; var server by rememberSaveable { mutableStateOf("") }; var choose by remember { mutableStateOf(listOf<JSONObject>()) }
    val context = androidx.compose.ui.platform.LocalContext.current
    LaunchedEffect(id, server) {
        if (id.isEmpty()) return@LaunchedEffect
        val ok = Api.attempt { while (isActive) {
            // While the browser is in front, a check may not get through. The code stays good, so ask again.
            val a = try { Api.post("login/check", "id" to id, "server" to server) } catch (e: Failure) { if (!e.offline) throw e; delay(2000); continue }
            if (a.optBoolean("done")) { Api.opened = true; reload(); Api.adding = false; Lock.forgetting = false; Api.changes++; break }; if (a.has("choose") && !a.isNull("choose")) { choose = a.list("choose"); break }; delay(2000) } }
        if (!ok) { id = ""; code = "" }
    }
    Column(Modifier.fillMaxSize().safeDrawingPadding().padding(24.dp), Arrangement.spacedBy(16.dp, Alignment.CenterVertically), Alignment.CenterHorizontally) {
        Text("Frontarr", style = MaterialTheme.typography.displaySmall, fontWeight = FontWeight.Bold)
        if (choose.isNotEmpty()) { Text("Which server should Frontarr use?"); choose.forEach { c -> Button({ server = c.s("id"); choose = listOf() }, Modifier.focusRing()) { Text(c.s("name")) } } }
        else if (code.isNotEmpty()) {
            Text("On any device, open plex.tv/link and enter this code:", textAlign = TextAlign.Center)
            Text(code, style = MaterialTheme.typography.displayLarge, fontWeight = FontWeight.Bold)
            OutlinedButton({ runCatching { context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse("https://plex.tv/link"))) } }, Modifier.focusRing()) { Text("Open plex.tv/link") }
            CircularProgressIndicator()
        } else {
            if (reset) Text("Sign in to Plex again as ${Api.person(Api.me?.s("name") ?: Lock.who)} and the lock comes off. Nothing else changes. Enter the code where that person is signed in to Plex.\n\nA child, or anyone without a Plex sign-in of their own: the owner of the server can sign in instead.", Modifier.widthIn(max = 520.dp), textAlign = TextAlign.Center)
            else if (adding) Text("Sign in with the Plex account to add. Enter the code where that person is signed in to Plex.", textAlign = TextAlign.Center)
            else if (Api.device.list("accounts").isNotEmpty()) {
                // Others who use this device can step in without signing in again.
                Text("Choose an account, or add one."); Box(Modifier.widthIn(max = 420.dp)) { WhoList(home = false) {} }
            } else Text("Use your Plex account.")
            Button({ Api.run { val s = Api.post("login/start", "code" to true, "reset" to reset); if (s.s("code").isEmpty()) throw Failure("${Api.server} didn’t give a sign-in code."); code = s.s("code"); id = s.s("id") } }, Modifier.focusRing()) { Text("Sign in with Plex") } }
        if (adding || reset) OutlinedButton({ Api.adding = false; Lock.forgetting = false }, Modifier.focusRing()) { Text("Cancel") }
        else {
            Text("Frontarr at ${Api.server}", textAlign = TextAlign.Center, color = MaterialTheme.colorScheme.onSurfaceVariant)
            TextButton({ Api.moving = true }, Modifier.focusRing()) { Text("Change addresses") }
        }
    }
}

@Composable
fun MiniPlayer(more: () -> Unit) = Surface(color = MaterialTheme.colorScheme.surfaceVariant) {
    Row(Modifier.fillMaxWidth().padding(8.dp, 6.dp), verticalAlignment = Alignment.CenterVertically) {
        Row(Modifier.weight(1f).focusRing().clickable(onClickLabel = "Show the queue", onClick = more).padding(4.dp), Arrangement.spacedBy(10.dp), Alignment.CenterVertically) {
            coil.compose.AsyncImage(Sound.art, null, Modifier.size(44.dp).clip(MaterialTheme.shapes.small))
            Column { Name(Sound.title, maxLines = 1, fontWeight = FontWeight.Medium); Dim(Sound.artist, lines = 1) }
        }
        TextButton({ Sound.controller?.run { if (isPlaying) pause() else play() } }, Modifier.focusRing()) { Text(if (Sound.playing) "Pause" else "Play") }
        TextButton({ Sound.controller?.seekToNextMediaItem() }, Modifier.focusRing()) { Text("Next") }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun QueueSheet(close: () -> Unit) = ModalBottomSheet(close, sheetState = rememberModalBottomSheetState(true)) {
    val m = Sound.controller
    var words by remember { mutableStateOf(false) }
    LazyColumn(Modifier.fillMaxWidth(), contentPadding = PaddingValues(20.dp, 0.dp, 20.dp, 32.dp)) {
        item {
            Column(Modifier.fillMaxWidth(), Arrangement.spacedBy(8.dp), Alignment.CenterHorizontally) {
                coil.compose.AsyncImage(Sound.art, null, Modifier.size(220.dp).clip(MaterialTheme.shapes.medium))
                Name(Sound.title, style = MaterialTheme.typography.titleLarge, textAlign = TextAlign.Center); Dim(Sound.artist)
                val d = maxOf(1L, Sound.duration)
                Slider(minOf(Sound.time, d).toFloat(), { Sound.time = it.toLong(); m?.seekTo(it.toLong()) }, Modifier.widthIn(max = 560.dp).named("Position"), valueRange = 0f..d.toFloat())
                Dim(clock(Sound.time) + " of " + clock(Sound.duration))
                Row { listOf<Pair<String, () -> Unit>>("Previous" to { m?.seekToPrevious() }, "−15 s" to { m?.seekBack() }, (if (Sound.playing) "Pause" else "Play") to { m?.run { if (isPlaying) pause() else play() } }, "+30 s" to { m?.seekForward() }, "Next" to { m?.seekToNextMediaItem() }).forEach { (t, f) -> TextButton(f, Modifier.focusRing(), contentPadding = PaddingValues(8.dp)) { Text(t) } } }
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) { Choice("Speed", listOf("0.8", "1.0", "1.25", "1.5", "1.75", "2.0").map { it to "$it×" }, "${Sound.speed}", show = true) { m?.setPlaybackSpeed(it.toFloat()) }; Choice("Sleep", Sleep.choices, Sleep.choice, show = true) { Sleep.set(it) }; if (Sleep.left.isNotEmpty()) Text(Sleep.left, Modifier.align(Alignment.CenterVertically), style = MaterialTheme.typography.bodySmall) }
                val song = Sound.queue.getOrNull(Sound.index)?.mediaId ?: ""
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedButton({ words = !words }, Modifier.focusRing()) { Text(if (words) "Hide lyrics" else "Lyrics") }
                    if (song.isNotEmpty()) OutlinedButton({ instantMix(song) }, Modifier.focusRing()) { Text("Instant mix") }
                    Choice("Quality", musicQualities, Api.settings.s("musicQuality"), show = true) { Api.keep("musicQuality", it); Api.notice = "From the next song." }
                    Choice("Loudness", musicLoudness, Api.settings.s("evenMusic").ifEmpty { "off" }, show = true) { Api.keep("evenMusic", it) }
                }
                OutlinedButton({ Sound.stop(); close() }, Modifier.focusRing()) { Text("Stop and clear") }
                if (words && song.isNotEmpty()) LyricsLines(song) { m?.seekTo(it) }
            }
        }
        item { Head("Queue", Modifier.padding(vertical = 12.dp)) }
        itemsIndexed(Sound.queue) { i, q ->
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                Text((if (i == Sound.index) "▶ " else "") + q.mediaMetadata.title, Modifier.weight(1f).focusRing().clickable { m?.seekToDefaultPosition(i) }.padding(8.dp, 12.dp), fontWeight = if (i == Sound.index) FontWeight.Bold else FontWeight.Normal)
                if (i > 0) TextButton({ m?.moveMediaItem(i, i - 1) }, Modifier.focusRing()) { Text("Up") }
                TextButton({ m?.removeMediaItem(i) }, Modifier.focusRing()) { Text("Remove") }
            }
        }
    }
}
