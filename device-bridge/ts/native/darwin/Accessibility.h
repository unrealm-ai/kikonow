#import <AppKit/AppKit.h>
#import <ApplicationServices/ApplicationServices.h>

static inline NSDictionary *Failure(NSString *code) {
    return @{@"error": code};
}

static inline BOOL Expired(NSDictionary *request) {
    return !([request[@"deadline"] doubleValue] > NSDate.date.timeIntervalSince1970 * 1000);
}

// One process owns one local selection. AX objects never cross the pipe.
@interface Accessibility : NSObject
- (NSDictionary *)choose:(NSDictionary *)labels;
- (NSDictionary *)handle:(NSDictionary *)request;
@end
