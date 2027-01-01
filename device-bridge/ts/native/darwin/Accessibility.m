#import "Accessibility.h"

static AXUIElementRef AX(id obj) {
    return (__bridge AXUIElementRef)obj;
}

static id Attribute(id node, NSString *key) {
    CFTypeRef value = NULL;
    if (AXUIElementCopyAttributeValue(AX(node), (__bridge CFStringRef)key, &value) != kAXErrorSuccess)
        return nil;
    return CFBridgingRelease(value);
}

// Distinguish a missing optional attribute from a failed accessibility request.
static BOOL AbsentOr(id node, NSString *key, id allowed) {
    CFTypeRef value = NULL;
    AXError status = AXUIElementCopyAttributeValue(AX(node), (__bridge CFStringRef)key, &value);
    if (status == kAXErrorAttributeUnsupported || status == kAXErrorNoValue) return YES;
    return status == kAXErrorSuccess && [CFBridgingRelease(value) isEqual:allowed];
}

static BOOL Standard(id window) {
    return [Attribute(window, @"AXRole") isEqual:@"AXWindow"] &&
        [Attribute(window, @"AXSubrole") isEqual:@"AXStandardWindow"] &&
        AbsentOr(window, @"AXMinimized", @NO) && AbsentOr(window, @"AXModal", @NO) &&
        AbsentOr(window, @"AXSheets", @[]);
}

static BOOL Unlocked(void) {
    NSDictionary *session = CFBridgingRelease(CGSessionCopyCurrentDictionary());
    return [session[(__bridge NSString *)kCGSessionOnConsoleKey] boolValue] &&
        [session[(__bridge NSString *)kCGSessionLoginDoneKey] boolValue] &&
        ![session[@"CGSSessionScreenIsLocked"] boolValue];
}

static NSArray *Children(id node, NSString *key, CFIndex limit) {
    CFArrayRef children = NULL;
    if (AXUIElementCopyAttributeValues(AX(node), (__bridge CFStringRef)key, 0, limit, &children) != kAXErrorSuccess)
        return @[];
    return CFBridgingRelease(children);
}

@implementation Accessibility {
    NSRunningApplication *_app;
    id _application, _window;
    NSString *_title;
    NSMutableDictionary *_targets;
}

- (NSDictionary *)choose:(NSDictionary *)labels {
    // No permission prompts or settings changes. Only the local operator sees this list.
    if (!AXIsProcessTrusted()) return Failure(@"permission_denied");
    if (!Unlocked()) return Failure(@"window_changed");
    NSPopUpButton *menu = [[NSPopUpButton alloc] initWithFrame:NSMakeRect(0, 0, 420, 30) pullsDown:NO];
    [menu addItemWithTitle:labels[@"choose"]];
    for (NSRunningApplication *app in NSWorkspace.sharedWorkspace.runningApplications) {
        if (app.activationPolicy != NSApplicationActivationPolicyRegular || app.terminated || app.hidden ||
            !app.localizedName || app.processIdentifier == getpid()) continue;
        id application = CFBridgingRelease(AXUIElementCreateApplication(app.processIdentifier));
        AXUIElementSetMessagingTimeout(AX(application), 0.2);
        for (id window in Children(application, @"AXWindows", 20)) {
            AXUIElementSetMessagingTimeout(AX(window), 0.2);
            if (!Standard(window)) continue;
            NSString *title = Attribute(window, @"AXTitle");
            if (![title isKindOfClass:NSString.class] || !title.length || title.length > 256) continue;
            [menu addItemWithTitle:[NSString stringWithFormat:@"%ld. %@ · %@", (long)menu.numberOfItems, app.localizedName, title]];
            menu.lastItem.representedObject = @[app, application, window, title];
        }
    }
    if (menu.numberOfItems < 2) return Failure(@"device_unavailable");
    NSAlert *dialog = [NSAlert new];
    dialog.messageText = labels[@"choose"];
    dialog.informativeText = labels[@"scope"];
    dialog.accessoryView = menu;
    [dialog addButtonWithTitle:labels[@"cancel"]];
    [dialog addButtonWithTitle:labels[@"confirm"]];
    if ([dialog runModal] != NSAlertSecondButtonReturn || menu.indexOfSelectedItem < 1) return Failure(@"cancelled");
    NSArray *choice = menu.selectedItem.representedObject;
    _app = choice[0];
    _application = choice[1];
    _window = choice[2];
    _title = choice[3];
    return @{@"ok": @YES};
}

- (NSDictionary *)check {
    if (!AXIsProcessTrusted()) return Failure(@"permission_denied");
    if (!Unlocked() || !_app.active || _app.terminated || _app.hidden ||
        NSWorkspace.sharedWorkspace.frontmostApplication.processIdentifier != _app.processIdentifier ||
        ![Attribute(_application, @"AXFocusedWindow") isEqual:_window] ||
        !Standard(_window) || ![Attribute(_window, @"AXTitle") isEqual:_title]) return Failure(@"window_changed");
    return nil;
}

- (NSDictionary *)inspect:(id)node identifier:(NSString *)identifier {
    pid_t pid;
    if (AXUIElementGetPid(AX(node), &pid) != kAXErrorSuccess || pid != _app.processIdentifier ||
        ![Attribute(node, @"AXWindow") isEqual:_window] ||
        !AbsentOr(node, @"AXSubrole", nil) || !AbsentOr(node, @"AXProtectedContent", @NO) ||
        !AbsentOr(node, @"AXHidden", @NO)) return nil;
    NSString *role = Attribute(node, @"AXRole");
    if (![@[@"AXTextField", @"AXButton", @"AXStaticText"] containsObject:role]) return nil;
    NSString *label = Attribute(node, @"AXTitle") ?: Attribute(node, @"AXDescription") ?: @"";
    id value = Attribute(node, @"AXValue");
    if (![label isKindOfClass:NSString.class] || [label lengthOfBytesUsingEncoding:NSUTF8StringEncoding] > 4096)
        return nil;
    BOOL field = [role isEqual:@"AXTextField"];
    if (field && ![value isKindOfClass:NSString.class]) return nil;
    NSMutableDictionary *control = [@{@"element_id": identifier, @"role": role, @"label": label, @"actions": @[]} mutableCopy];
    if ([value isKindOfClass:NSString.class]) {
        if ([value lengthOfBytesUsingEncoding:NSUTF8StringEncoding] > 4096) return nil;
        control[@"value"] = value;
    }
    if ([Attribute(node, @"AXEnabled") isEqual:@YES]) {
        Boolean writable = false;
        if (field && AXUIElementIsAttributeSettable(AX(node), CFSTR("AXValue"), &writable) == kAXErrorSuccess && writable)
            control[@"actions"] = @[@"set_text"];
        if ([role isEqual:@"AXButton"] && label.length) control[@"actions"] = @[@"press"];
    }
    return control;
}

- (NSDictionary *)observe:(NSDictionary *)request {
    _targets = [NSMutableDictionary dictionary];
    NSMutableArray *pending = [NSMutableArray arrayWithObject:_window];
    NSMutableArray *elements = [NSMutableArray array];
    for (int visited = 0; pending.count && visited < 128 && elements.count < 32; ++visited) {
        if (Expired(request)) return Failure(@"expired");
        if (visited % 8 == 0) {
            NSDictionary *invalid = [self check];
            if (invalid) return invalid;
        }
        id node = pending.lastObject;
        [pending removeLastObject];
        AXUIElementSetMessagingTimeout(AX(node), 0.2);
        NSString *role = Attribute(node, @"AXRole");
        if ([role isEqual:@"AXSheet"] || [role isEqual:@"AXDrawer"]) return Failure(@"window_changed");
        if (node == _window || [@[@"AXGroup", @"AXScrollArea", @"AXWebArea"] containsObject:role]) {
            for (id child in Children(node, @"AXChildren", 128).reverseObjectEnumerator) [pending addObject:child];
            continue;
        }
        NSString *identifier = NSUUID.UUID.UUIDString;
        NSDictionary *item = [self inspect:node identifier:identifier];
        if (!item) continue;
        [elements addObject:item];
        if ([item[@"actions"] count]) _targets[identifier] = node;
    }
    return [self check] ?: @{@"elements": elements};
}

- (NSDictionary *)handle:(NSDictionary *)request {
    if ([request[@"op"] isEqual:@"snapshot"]) return [self observe:request];
    NSDictionary *invalid = [self check];
    if (invalid) return invalid;
    NSDictionary *target = request[@"target"];
    NSString *identifier = target[@"element_id"];
    id node = _targets[identifier];
    _targets = nil;
    if (!node || ![[self inspect:node identifier:identifier] isEqual:target] ||
        ![target[@"actions"] containsObject:request[@"op"]]) return Failure(@"stale_snapshot");
    // Queries may block on the other process. Recheck window identity and expiry at dispatch.
    invalid = [self check];
    if (invalid) return invalid;
    if (Expired(request)) return Failure(@"expired");
    AXError status = [request[@"op"] isEqual:@"press"]
        ? AXUIElementPerformAction(AX(node), CFSTR("AXPress"))
        : AXUIElementSetAttributeValue(AX(node), CFSTR("AXValue"), (__bridge CFStringRef)request[@"text"]);
    return status == kAXErrorSuccess ? @{@"ok": @YES} : Failure(@"outcome_unknown");
}
@end
