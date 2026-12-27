#import <AppKit/AppKit.h>
#import <Carbon/Carbon.h>
#import "_cgo_export.h"
#import "clipboard_darwin.h"

static const NSUInteger maxTextBytes = 8 * 1024 * 1024;
static NSString *const sourceType = @"org.nspasteboard.source";
static NSString *const utf16Type = @"public.utf16-external-plain-text";

static NSString *label(NSString *english, NSString *chinese) {
    return [NSLocale.preferredLanguages.firstObject hasPrefix:@"zh"] ? chinese : english;
}

static BOOL sensitiveApp(NSString *source) {
    NSString *name = source.lowercaseString;
    for (NSString *part in @[@"1password", @"agilebits", @"bitwarden", @"keepass",
                              @"lastpass", @"keychain", @"passwords", @"dashlane",
                              @"protonpass", @"strongbox", @"enpass", @"keepersecurity"]) {
        if ([name containsString:part]) return YES;
    }
    return NO;
}

static BOOL richIsText(NSPasteboardItem *item, NSPasteboardType type) {
    NSData *data = [item dataForType:type];
    if (!data.length || data.length > maxTextBytes) return NO;
    if ([type isEqualToString:NSPasteboardTypeRTF]) {
        NSString *rtf = [[NSString alloc] initWithData:data encoding:NSISOLatin1StringEncoding];
        if (![rtf hasPrefix:@"{\\rtf"]) return NO;
        // RTF control words are ASCII, even when the document text is not.
        return [rtf rangeOfString:@"\\\\(?:pict|object|objdata|bin|NeXTGraphic|field|shp|attachment)[a-z]*\\b"
                          options:NSRegularExpressionSearch | NSCaseInsensitiveSearch].location == NSNotFound;
    }
    NSString *html = [[NSString alloc] initWithData:data encoding:NSUTF8StringEncoding];
    unichar nul = 0;
    if (!html || [html containsString:[NSString stringWithCharacters:&nul length:1]]) return NO;
    // Only admit text-oriented element names. Unknown elements can carry
    // media or attachments whose fallback text cannot represent the selection.
    NSString *pattern = @"<\\s*/?\\s*(?!(?:html|head|body|meta|title|style|div|span|p|br|hr|a|b|strong|i|em|u|s|del|ins|small|big|font|sub|sup|h[1-6]|pre|code|blockquote|ul|ol|li|dl|dt|dd|table|caption|thead|tbody|tfoot|tr|td|th|col|colgroup|mark|wbr)(?=[\\s/>]))[a-z]";
    if ([html rangeOfString:pattern options:NSRegularExpressionSearch | NSCaseInsensitiveSearch].location != NSNotFound) return NO;
    return [html rangeOfString:@"(?:\\b(?:src|srcset|background|download)\\s*=|url\\s*\\(|\\\\|&#|<\\s*\\?)"
                       options:NSRegularExpressionSearch | NSCaseInsensitiveSearch].location == NSNotFound;
}

static NSData *safeText(NSPasteboard *board, NSString **source, BOOL *rich) {
    NSArray<NSPasteboardItem *> *items = board.pasteboardItems;
    if (items.count != 1) return nil;
    NSPasteboardItem *item = items.firstObject;
    NSArray<NSPasteboardType> *types = item.types;
    if (![types containsObject:NSPasteboardTypeString]) return nil;

    // Unknown representations may be a file promise, image, private payload,
    // or confidentiality marker. Classify every type before reading text.
    for (NSPasteboardType type in types) {
        if ([type isEqualToString:NSPasteboardTypeRTF] || [type isEqualToString:NSPasteboardTypeHTML]) {
            *rich = YES;
        } else if (![type isEqualToString:NSPasteboardTypeString] &&
                   ![type isEqualToString:utf16Type] && ![type isEqualToString:sourceType]) {
            return nil;
        }
    }
    if ([types containsObject:sourceType]) {
        NSString *declaredSource = [item stringForType:sourceType];
        if (!declaredSource.length || sensitiveApp(declaredSource)) return nil;
        *source = declaredSource;
    }
    if (sensitiveApp(*source)) return nil;
    for (NSPasteboardType type in types) {
        if (([type isEqualToString:NSPasteboardTypeRTF] || [type isEqualToString:NSPasteboardTypeHTML]) &&
            !richIsText(item, type)) return nil;
    }
    NSData *data = [item dataForType:NSPasteboardTypeString];
    if (!data || data.length > maxTextBytes) return nil;
    NSString *decoded = [[NSString alloc] initWithData:data encoding:NSUTF8StringEncoding];
    if ([types containsObject:utf16Type]) {
        NSData *alternate = [item dataForType:utf16Type];
        if (!alternate || alternate.length > maxTextBytes * 2 + 2 ||
            ![decoded isEqualToString:[[NSString alloc] initWithData:alternate encoding:NSUTF16StringEncoding]]) return nil;
    }
    return decoded ? data : nil;
}

static BOOL replaceText(NSPasteboard *board, NSInteger generation, NSData *text, NSInteger *written) {
    NSPasteboardItem *replacement = [[NSPasteboardItem alloc] init];
    if (![replacement setData:text forType:NSPasteboardTypeString]) return NO;
    if (board.changeCount != generation) return NO;
    NSInteger claimed = [board clearContents];
    if (claimed != generation + 1 || board.changeCount != claimed) return NO;
    if (![board writeObjects:@[replacement]]) return NO;
    if (board.changeCount != claimed) return NO;
    *written = claimed;
    return YES;
}

@interface PDApp : NSObject <NSApplicationDelegate, NSMenuDelegate>
@property(nonatomic, strong) NSPasteboard *board;
@property(nonatomic, strong) NSStatusItem *status;
@property(nonatomic, strong) NSMenuItem *automatic;
@property(nonatomic, strong) NSMenuItem *skip;
@property(nonatomic, strong) NSMenuItem *links;
@property(nonatomic, strong) NSTimer *timer;
@property(nonatomic, copy) NSString *lastFront;
@property(nonatomic, copy) NSString *lastSource;
@property(nonatomic) NSInteger seen;
@property(nonatomic) BOOL privateBoard;
@property(nonatomic) BOOL editing;
@property(nonatomic) BOOL processing;
@property(nonatomic) BOOL frontChanged;
@property(nonatomic) NSInteger lastWrite;
@property(nonatomic) EventHotKeyRef hotkey;
@property(nonatomic) EventHandlerRef hotkeyHandler;
- (void)clean:(id)sender;
@end

static PDApp *app;

static OSStatus onHotkey(EventHandlerCallRef next, EventRef event, void *context) {
    EventHotKeyID id = {};
    OSStatus result = GetEventParameter(event, kEventParamDirectObject, typeEventHotKeyID,
                                        NULL, sizeof(id), NULL, &id);
    if (result != noErr || id.signature != 'PDcp' || id.id != 1) return eventNotHandledErr;
    [(__bridge PDApp *)context clean:nil];
    return noErr;
}

@implementation PDApp

- (NSString *)front {
    if (self.privateBoard) return @"local.plaindrop.test";
    return NSWorkspace.sharedWorkspace.frontmostApplication.bundleIdentifier ?: @"";
}

- (NSMenuItem *)add:(NSMenu *)menu title:(NSString *)title action:(SEL)action key:(NSString *)key {
    NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:title action:action keyEquivalent:key];
    item.target = self;
    [menu addItem:item];
    return item;
}

- (void)applicationDidFinishLaunching:(NSNotification *)notification {
    self.seen = self.board.changeCount;
    self.lastWrite = -1;
    self.lastFront = [self front];
    self.lastSource = @"";
    if (!self.privateBoard) {
        [NSWorkspace.sharedWorkspace.notificationCenter addObserver:self
                selector:@selector(frontChanged:) name:NSWorkspaceDidActivateApplicationNotification object:nil];
    }
    self.status = [NSStatusBar.systemStatusBar statusItemWithLength:NSSquareStatusItemLength];
    NSImage *icon = [NSImage imageWithSystemSymbolName:@"text.document"
                             accessibilityDescription:@"PlainDrop"];
    icon.template = YES;
    self.status.button.image = icon;
    if (!icon) self.status.button.title = @"≡";
    self.status.button.toolTip = @"PlainDrop";

    NSMenu *menu = [[NSMenu alloc] initWithTitle:@"PlainDrop"];
    menu.delegate = self;
    self.automatic = [self add:menu title:label(@"Clean Automatically", @"自动清理") action:@selector(toggle:) key:@""];
    self.automatic.tag = 1;
    self.skip = [self add:menu title:label(@"Skip Next Copy", @"仅跳过下次复制") action:@selector(toggle:) key:@""];
    self.skip.tag = 2;
    NSMenuItem *clean = [self add:menu title:label(@"Clean Now", @"立即清理") action:@selector(clean:) key:@""];
    self.links = [self add:menu title:label(@"Remove Link Tracking", @"移除链接追踪参数") action:@selector(toggle:) key:@""];
    self.links.tag = 3;
    [menu addItem:NSMenuItem.separatorItem];
    [self add:menu title:label(@"Settings…", @"设置…") action:@selector(settings:) key:@","];
    [self add:menu title:label(@"Quit PlainDrop", @"退出 PlainDrop") action:@selector(quit:) key:@"q"];
    self.status.menu = menu;
    pd_refresh();

    if (!self.privateBoard) {
        EventTypeSpec spec = {kEventClassKeyboard, kEventHotKeyPressed};
        EventHandlerRef handler = NULL;
        EventHotKeyRef hotkey = NULL;
        OSStatus result = InstallEventHandler(GetApplicationEventTarget(), onHotkey, 1, &spec,
                                               (__bridge void *)self, &handler);
        if (result == noErr) {
            self.hotkeyHandler = handler;
            EventHotKeyID hotkeyID = {'PDcp', 1};
            result = RegisterEventHotKey(kVK_ANSI_P, cmdKey | optionKey | shiftKey, hotkeyID,
                                         GetApplicationEventTarget(), 0, &hotkey);
            if (result == noErr) {
                self.hotkey = hotkey;
                clean.keyEquivalent = @"p";
                clean.keyEquivalentModifierMask = NSEventModifierFlagCommand | NSEventModifierFlagOption | NSEventModifierFlagShift;
            }
        }
    }

    self.timer = [NSTimer timerWithTimeInterval:0.25 target:self selector:@selector(tick:)
                                       userInfo:nil repeats:YES];
    self.timer.tolerance = 0.04;
    [NSRunLoop.mainRunLoop addTimer:self.timer forMode:NSRunLoopCommonModes];
}

- (void)applicationWillTerminate:(NSNotification *)notification {
    [self.timer invalidate];
    if (!self.privateBoard) [NSWorkspace.sharedWorkspace.notificationCenter removeObserver:self];
    if (self.hotkey) UnregisterEventHotKey(self.hotkey);
    if (self.hotkeyHandler) RemoveEventHandler(self.hotkeyHandler);
}

- (void)processGeneration:(BOOL)manual {
    NSInteger generation = self.board.changeCount;
    BOOL fresh = generation != self.seen;
    if (!fresh && (!manual || generation == self.lastWrite)) return;
    NSString *source = self.lastSource;
    NSString *front = [self front];
    if (fresh) {
        source = !self.frontChanged && [front isEqualToString:self.lastFront] ? front : @"";
        self.lastSource = source;
        self.seen = generation;
    }

    BOOL rich = NO;
    NSData *data = nil;
    if ((manual || self.automatic.state == NSControlStateValueOn) &&
        (source.length || manual) && !sensitiveApp(front)) {
        data = safeText(self.board, &source, &rich);
    }
    if (self.board.changeCount != generation) return;

    if (fresh) self.lastSource = source;
    int outputLength = 0;
    void *output = pd_process((char *)data.bytes, (int)data.length, (char *)source.UTF8String,
                              rich, data == nil, manual, &outputLength);
    if (!output) return;

    NSData *plain = [NSData dataWithBytesNoCopy:output length:(NSUInteger)outputLength freeWhenDone:YES];
    NSInteger written;
    if (replaceText(self.board, generation, plain, &written)) {
        self.seen = written;
        self.lastWrite = written;
    }
}

- (void)process:(BOOL)manual {
    if (self.processing) return;
    self.processing = YES;
    @try {
        [self processGeneration:manual];
    } @finally {
        self.processing = NO;
    }
}

- (void)frontChanged:(NSNotification *)notification {
    self.frontChanged = YES;
}

- (void)tick:(NSTimer *)timer {
    if (!self.editing) [self process:NO];
    self.lastFront = [self front];
    self.frontChanged = NO;
}

- (void)toggle:(NSMenuItem *)item {
    // Resolve an already-observed copy under the previous settings.
    [self tick:nil];
    pd_change((int)item.tag, NULL);
}
- (void)clean:(id)sender {
    if (!self.editing) [self process:YES];
}
- (void)quit:(id)sender { [NSApp terminate:nil]; }
- (void)menuNeedsUpdate:(NSMenu *)menu { pd_refresh(); }

- (void)settings:(id)sender {
    if (self.editing) return;
    self.editing = YES;
    NSAlert *alert = [[NSAlert alloc] init];
    alert.messageText = label(@"Excluded Applications", @"排除应用");
    alert.informativeText = label(@"Enter one bundle identifier per line.", @"每行输入一个应用的 Bundle ID。");
    [alert addButtonWithTitle:label(@"Save", @"保存")];
    [alert addButtonWithTitle:label(@"Cancel", @"取消")];
    NSScrollView *scroll = [[NSScrollView alloc] initWithFrame:NSMakeRect(0, 0, 350, 130)];
    scroll.hasVerticalScroller = YES;
    scroll.borderType = NSBezelBorder;
    NSTextView *editor = [[NSTextView alloc] initWithFrame:scroll.contentView.bounds];
    editor.verticallyResizable = YES;
    editor.autoresizingMask = NSViewWidthSizable;
    editor.font = [NSFont monospacedSystemFontOfSize:13 weight:NSFontWeightRegular];
    editor.automaticQuoteSubstitutionEnabled = NO;
    editor.automaticDashSubstitutionEnabled = NO;
    editor.continuousSpellCheckingEnabled = NO;
    char *excluded = pd_exclusions();
    editor.string = [NSString stringWithUTF8String:excluded] ?: @"";
    free(excluded);
    scroll.documentView = editor;
    alert.accessoryView = scroll;
    [alert.window setInitialFirstResponder:editor];
    [NSApp activate];
    if ([alert runModal] == NSAlertFirstButtonReturn) {
        pd_change(4, (char *)editor.string.UTF8String);
    }
    self.lastFront = @"";
    self.editing = NO;
}
@end

void pd_menu_state(int automatic, int skip, int links) {
    app.automatic.state = automatic ? NSControlStateValueOn : NSControlStateValueOff;
    app.skip.state = skip ? NSControlStateValueOn : NSControlStateValueOff;
    app.links.state = links ? NSControlStateValueOn : NSControlStateValueOff;
    app.status.button.appearsDisabled = !automatic;
}

void pd_save_error(void) {
    NSAlert *alert = [[NSAlert alloc] init];
    alert.messageText = label(@"Settings could not be saved", @"无法保存设置");
    [NSApp activate];
    [alert runModal];
}

void pd_run(const char *privateBoard) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
        app = [[PDApp alloc] init];
        app.privateBoard = privateBoard && *privateBoard;
        app.board = app.privateBoard ? [NSPasteboard pasteboardWithName:[NSString stringWithUTF8String:privateBoard]]
                                     : NSPasteboard.generalPasteboard;
        NSApp.delegate = app;
        [NSApp run];
        NSApp.delegate = nil;
        app = nil;
    }
}

static BOOL seed(NSPasteboard *board, NSDictionary<NSString *, NSString *> *values, BOOL multi) {
    NSPasteboardItem *item = [[NSPasteboardItem alloc] init];
    for (NSString *type in values) {
        NSData *data = [values[type] dataUsingEncoding:NSUTF8StringEncoding];
        if (![item setData:data forType:type]) return NO;
    }
    NSPasteboardItem *other = [[NSPasteboardItem alloc] init];
    [other setString:@"second" forType:NSPasteboardTypeString];
    [board clearContents];
    return [board writeObjects:multi ? @[item, other] : @[item]];
}

int pd_private_test(void) {
    @autoreleasepool {
        NSPasteboard *board = [NSPasteboard pasteboardWithUniqueName];
        @try {
            NSArray *fixtures = @[
                @[@{NSPasteboardTypeString: @"你好", NSPasteboardTypeHTML: @"<b>你好</b>"}, @YES],
                @[@{NSPasteboardTypeString: @"text", NSPasteboardTypeRTF: @"{\\rtf1 text}"}, @YES],
                @[@{NSPasteboardTypeString: @"text", NSPasteboardTypeRTF: @"{\\rtf1 {\\pict 1234}}"}, @NO],
                @[@{NSPasteboardTypeString: @"text", NSPasteboardTypeRTF: @"{\\rtf1 {\\object\\objdata 1234}}"}, @NO],
                @[@{NSPasteboardTypeString: @"text", NSPasteboardTypeHTML: @"<b>text<img src='x'></b>"}, @NO],
                @[@{NSPasteboardTypeString: @"text", NSPasteboardTypeHTML: @"<span style='background:url(x)'>text</span>"}, @NO],
                @[@{NSPasteboardTypeString: @"text", NSPasteboardTypeHTML: @"<object>text</object>"}, @NO],
                @[@{NSPasteboardTypeString: @"file", NSPasteboardTypeFileURL: @"file:///unused"}, @NO],
                @[@{NSPasteboardTypeString: @"image", NSPasteboardTypePNG: @"mock"}, @NO],
                @[@{NSPasteboardTypeString: @"secret", @"org.nspasteboard.ConcealedType": @""}, @NO],
                @[@{NSPasteboardTypeString: @"secret", @"org.nspasteboard.TransientType": @""}, @NO],
                @[@{NSPasteboardTypeString: @"secret", sourceType: @"com.agilebits.onepassword7"}, @NO],
                @[@{NSPasteboardTypeString: @"unknown", @"local.example.private": @"data"}, @NO],
                @[@{NSPasteboardTypeHTML: @"<b>text</b>"}, @NO],
            ];
            for (NSUInteger index = 0; index < fixtures.count; index++) {
                NSArray *fixture = fixtures[index];
                if (!seed(board, fixture[0], NO)) return (int)(100 + index);
                NSInteger generation = board.changeCount;
                NSString *source = @"local.example.editor";
                BOOL rich = NO;
                NSData *data = safeText(board, &source, &rich);
                BOOL accepted = [fixture[1] boolValue];
                if ((data != nil) != accepted || (accepted && !rich)) return (int)(200 + index);
                if (board.changeCount != generation) return (int)(300 + index);
                if (accepted) {
                    NSInteger written;
                    if (!replaceText(board, generation, data, &written) || board.changeCount != written) return (int)(400 + index);
                    if (![board.pasteboardItems.firstObject.types isEqualToArray:@[NSPasteboardTypeString]]) return (int)(500 + index);
                    if (![[board stringForType:NSPasteboardTypeString] isEqualToString:fixture[0][NSPasteboardTypeString]]) return (int)(600 + index);
                }
            }
            if (!seed(board, @{NSPasteboardTypeString: @"first"}, YES)) return 701;
            NSString *source = @"local.example.editor";
            BOOL rich = NO;
            if (safeText(board, &source, &rich)) return 702;
            if (!seed(board, @{NSPasteboardTypeString: @"previous"}, NO)) return 703;
            NSInteger stale = board.changeCount;
            if (!seed(board, @{NSPasteboardTypeString: @"newer"}, NO)) return 704;
            NSInteger written;
            if (replaceText(board, stale, [@"stale" dataUsingEncoding:NSUTF8StringEncoding], &written)) return 705;
            if (![[board stringForType:NSPasteboardTypeString] isEqualToString:@"newer"]) return 706;
            source = @"com.apple.Passwords";
            if (safeText(board, &source, &rich)) return 707;
            return 0;
        } @finally {
            [board releaseGlobally];
        }
    }
}
