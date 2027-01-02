#import "Accessibility.h"

// This private test form only touches its own AppKit objects.
@interface DemoForm : NSObject <NSWindowDelegate>
@end

@implementation DemoForm {
    NSWindow *_window;
    NSTextField *_input, *_result;
    NSButton *_echo;
    NSArray *_observed;
}

- (void)open:(NSDictionary *)labels {
    _window = [[NSPanel alloc] initWithContentRect:NSMakeRect(0, 0, 420, 200)
        styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskNonactivatingPanel
        backing:NSBackingStoreBuffered defer:NO];
    _window.hidesOnDeactivate = NO;
    ((NSPanel *)_window).becomesKeyOnlyIfNeeded = YES;
    _window.releasedWhenClosed = NO;
    _window.delegate = self;
    _window.title = labels[@"title"];
    _input = [NSTextField textFieldWithString:@""];
    // Only the approved device action may populate a model-visible field.
    _input.editable = NO;
    _input.selectable = NO;
    _input.placeholderString = labels[@"placeholder"];
    _input.accessibilityLabel = labels[@"input"];
    _input.frame = NSMakeRect(24, 138, 372, 28);
    _echo = [NSButton buttonWithTitle:labels[@"echo"] target:self action:@selector(echo:)];
    _echo.frame = NSMakeRect(20, 80, 100, 32);
    _result = [NSTextField labelWithString:@""];
    _result.accessibilityLabel = labels[@"result"];
    _result.frame = NSMakeRect(24, 22, 372, 40);
    for (NSView *view in @[_input, _echo, _result]) [_window.contentView addSubview:view];
    [_window center];
    [_window orderFront:nil];
}

- (void)echo:(id)sender {
    _result.stringValue = _input.stringValue;
}

- (void)windowWillClose:(NSNotification *)notification {
    [NSApp terminate:nil];
}

- (NSArray *)controls {
    return @[
        @{@"element_id": @"input", @"role": @"AXTextField", @"label": _input.accessibilityLabel,
          @"value": _input.stringValue, @"actions": @[@"set_text"]},
        @{@"element_id": @"echo", @"role": @"AXButton", @"label": _echo.title, @"actions": @[@"press"]},
        @{@"element_id": @"result", @"role": @"AXStaticText", @"label": _result.accessibilityLabel,
          @"value": _result.stringValue, @"actions": @[]}
    ];
}

- (NSDictionary *)handle:(NSDictionary *)request {
    if (!_window.visible || _window.attachedSheet) return Failure(@"window_changed");
    if ([_input.stringValue lengthOfBytesUsingEncoding:NSUTF8StringEncoding] > 4096)
        return Failure(@"invalid_arguments");
    if ([request[@"op"] isEqual:@"snapshot"]) {
        _observed = [self controls];
        return @{@"elements": _observed};
    }
    NSArray *previous = _observed;
    _observed = nil;
    if (![previous isEqual:[self controls]]) return Failure(@"stale_snapshot");
    if (Expired(request)) return Failure(@"expired");
    if ([request[@"op"] isEqual:@"set_text"] && [request[@"target"] isEqual:previous[0]]) {
        _input.stringValue = request[@"text"];
    } else if ([request[@"op"] isEqual:@"press"] && [request[@"target"] isEqual:previous[1]]) {
        [_echo performClick:nil];
    } else {
        return Failure(@"permission_denied");
    }
    return @{@"ok": @YES};
}
@end

static void reply(NSDictionary *message) {
    NSData *line = [NSJSONSerialization dataWithJSONObject:message options:0 error:nil];
    if (!line || fwrite(line.bytes, 1, line.length, stdout) != line.length ||
        fputc('\n', stdout) == EOF || fflush(stdout)) _exit(1);
}

int main(int argc, const char *argv[]) {
    @autoreleasepool {
        if (argc != 2 || (strcmp(argv[1], "demo") && strcmp(argv[1], "picker"))) return 1;
        BOOL demo = !strcmp(argv[1], "demo");
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
        DemoForm *form = demo ? [DemoForm new] : nil;
        Accessibility *picker = demo ? nil : [Accessibility new];
        // Never use the command line or environment to transport text or credentials.
        dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
            char line[96 * 1024];
            BOOL started = NO;
            while (fgets(line, sizeof(line), stdin)) {
                @autoreleasepool {
                    if (!strchr(line, '\n')) _exit(1);
                    NSData *data = [NSData dataWithBytes:line length:strlen(line)];
                    id message = [NSJSONSerialization JSONObjectWithData:data options:0 error:nil];
                    if (![message isKindOfClass:NSDictionary.class]) _exit(1);
                    dispatch_sync(dispatch_get_main_queue(), ^{
                        if (!started) {
                            if (![message[@"op"] isEqual:@"start"]) _exit(1);
                            if (demo) [form open:message[@"labels"]];
                            reply(demo ? @{@"ok": @YES} : [picker choose:message[@"labels"]]);
                        } else {
                            reply(demo ? [form handle:message] : [picker handle:message]);
                        }
                    });
                    started = YES;
                }
            }
            _exit(0);
        });
        [NSApp run];
    }
    return 0;
}
