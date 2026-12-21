// Copyright (c) 2025 Jonas van den Berg
// This file is licensed under the BSD 3-Clause License.

#include <errno.h>
#include <signal.h>
#include <stdarg.h>
#include <stdio.h>
#include <stdlib.h>
#include <sys/sysctl.h>
#include <unistd.h>

#import <CoreFoundation/CoreFoundation.h>
#import <Foundation/Foundation.h>

#import "MediaRemote.h"
#import "MediaRemoteAdapter.h"
#import "MediaRemoteAdapterKeys.h"

static CFRunLoopRef _runLoop = NULL;
static dispatch_queue_t _queue;
static NSArray<NSString *> *_targetBundleIdentifiers = NULL;

static void printOut(NSString *message) {
    fprintf(stdout, "%s\n", [message UTF8String]);
    fflush(stdout);
}

static void printErr(NSString *message) {
    fprintf(stderr, "%s\n", [message UTF8String]);
    fflush(stderr);
}

static NSString *formatError(NSError *error) {
    return
    [NSString stringWithFormat:@"%@ (%@:%ld)", [error localizedDescription],
     [error domain], (long)[error code]];
}

static NSString *serializeData(NSDictionary *data, NSString *notificationName) {
    NSError *error;
    NSDictionary *wrappedData = @{
        @"notificationName": notificationName,
        @"payload" : data != nil ? data : @{},
    };
    NSData *serialized = [NSJSONSerialization dataWithJSONObject:wrappedData
                                                         options:0
                                                           error:&error];
    if (!serialized) {
        printErr([NSString stringWithFormat:@"Failed for serialize data: %@",
                  formatError(error)]);
        return nil;
    }
    return [[[NSString alloc] initWithData:serialized encoding:NSUTF8StringEncoding] autorelease];
}

static NSMutableDictionary * convertNowPlayingInformation(NSDictionary *information) {

    if (!information) {
        return nil;
    }

    NSMutableDictionary *data = [NSMutableDictionary dictionary];

    void (^setKey)(id, id) = ^(id key, id fromKey) {
        id value = [NSNull null];
        if (information != nil) {
            id result =
            information[fromKey];
            if (result != nil) {
                value = result;
            }
        }
        [data setObject:value forKey:key];
    };

    void (^setValue)(id, id (^)(void)) = ^(id key, id (^evaluate)(void)) {
        id value = nil;
        if (information != nil) {
            value = evaluate();
        }
        if (value != nil) {
            [data setObject:value forKey:key];
        } else {
            [data setObject:[NSNull null] forKey:key];
        }
    };

    setKey(kTitle, kMRMediaRemoteNowPlayingInfoTitle);
    setKey(kArtist, kMRMediaRemoteNowPlayingInfoArtist);
    setKey(kAlbum, kMRMediaRemoteNowPlayingInfoAlbum);
    setKey(@"uniqueIdentifier", kMRMediaRemoteNowPlayingInfoUniqueIdentifier);
    setValue(kDurationMicros, ^id {
        id duration =
        information[kMRMediaRemoteNowPlayingInfoDuration];
        if (duration != nil) {
            NSTimeInterval durationMicros = [duration doubleValue] * 1000 * 1000;
            if (isinf(durationMicros) || isnan(durationMicros)) {
                return nil;
            }
            return @(floor(durationMicros));
        }
        return nil;
    });
    setValue(kElapsedTimeMicros, ^id {
        id elapsedTimeValue =
        information[kMRMediaRemoteNowPlayingInfoElapsedTime];
        if (elapsedTimeValue != nil) {
            NSTimeInterval elapsedTimeMicros =
            [elapsedTimeValue doubleValue] * 1000 * 1000;
            if (isinf(elapsedTimeMicros) || isnan(elapsedTimeMicros)) {
                return nil;
            }
            return @(floor(elapsedTimeMicros));
        }
        return nil;
    });
    setValue(kTimestampEpochMicros, ^id {
        NSDate *timestampValue =
        information[kMRMediaRemoteNowPlayingInfoTimestamp];
        if (timestampValue != nil) {
            NSTimeInterval timestampEpoch = [timestampValue timeIntervalSince1970];
            NSTimeInterval timestampEpochMicro = timestampEpoch * 1000 * 1000;
            return @(floor(timestampEpochMicro));
        }
        return nil;
    });
    setKey(kArtworkMimeType, kMRMediaRemoteNowPlayingInfoArtworkMIMEType);
    setValue(kArtworkDataBase64, ^id {
        NSData *artworkDataValue =
        (NSData *)information[kMRMediaRemoteNowPlayingInfoArtworkData];
        if (artworkDataValue != nil) {
            return [artworkDataValue base64EncodedStringWithOptions:0];
        }
        return nil;
    });

    return data;
}


// Always sends the full data payload. No more diffing.
static void printData(NSDictionary *data, NSString *notificationName) {
    NSString *serialized = serializeData(data, notificationName);
    if (serialized != nil) {
        printOut(serialized);
    }
}

static NSString *sourceIdentifier(_MRNowPlayingClientProtobuf *client) {
    NSString *parent = client.parentApplicationBundleIdentifier;
    return parent.length ? parent : client.bundleIdentifier;
}

static BOOL allowedSource(NSString *identifier) {
    return !_targetBundleIdentifiers.count ||
        (identifier.length && [_targetBundleIdentifiers containsObject:identifier]);
}

static void processNowPlayingInfo(NSDictionary *info, BOOL playing, NSString *identifier) {
    id title = info[kMRMediaRemoteNowPlayingInfoTitle];
    if (!allowedSource(identifier) || ![title isKindOfClass:[NSString class]] || ![title length]) {
        printData(nil, kMRMediaRemoteNowPlayingInfoDidChangeNotification);
        return;
    }
    NSMutableDictionary *data = convertNowPlayingInformation(info);
    data[kIsPlaying] = @(playing);
    data[kBundleIdentifier] = identifier;
    printData(data, kMRMediaRemoteNowPlayingInfoDidChangeNotification);
}

static void processPlaybackState(id playbackState) {
    if (playbackState) {
        printData(@{ @"playbackState": @([playbackState integerValue])}, kMRMediaRemoteNowPlayingApplicationPlaybackStateDidChangeNotification);
    } else {
        printData(nil, kMRMediaRemoteNowPlayingApplicationPlaybackStateDidChangeNotification);
    }

}

static void fetchAndProcess(void (^completion)(void)) {
    MRMediaRemoteGetNowPlayingClient(_queue, ^(_MRNowPlayingClientProtobuf *before) {
        NSString *identifier = sourceIdentifier(before);
        if (!allowedSource(identifier)) {
            printData(nil, kMRMediaRemoteNowPlayingInfoDidChangeNotification);
            if (completion) completion();
            return;
        }
        MRMediaRemoteGetNowPlayingInfo(_queue, ^(CFDictionaryRef information) {
            NSDictionary *info = (__bridge NSDictionary *)information;
            MRMediaRemoteGetNowPlayingApplicationIsPlaying(_queue, ^(Boolean isPlaying) {
                MRMediaRemoteGetNowPlayingClient(_queue, ^(_MRNowPlayingClientProtobuf *after) {
                    NSString *current = sourceIdentifier(after);
                    if (_targetBundleIdentifiers.count && ![identifier isEqualToString:current]) {
                        printData(nil, kMRMediaRemoteNowPlayingInfoDidChangeNotification);
                    } else {
                        processNowPlayingInfo(info, isPlaying, current);
                    }
                    if (completion) completion();
                });
            });
        });
    });
}

void bootstrap(void) {
    _queue = dispatch_queue_create("mediaremote-adapter", DISPATCH_QUEUE_SERIAL);

    // Read the target bundle identifier from the environment variable.
    // This is set by the Perl script based on the `--id` command-line argument.
    const char *bundleIdEnv = getenv("MEDIAREMOTEADAPTER_bundle_identifier");
    if (bundleIdEnv != NULL) {
        _targetBundleIdentifiers = [[[NSString stringWithUTF8String:bundleIdEnv] componentsSeparatedByString:@"|"] copy];
    }
}

void loop(void) {
    _runLoop = CFRunLoopGetCurrent();

    MRMediaRemoteRegisterForNowPlayingNotifications(_queue);

    dispatch_async(_queue, ^{
        fetchAndProcess(nil);
    });

    NSNotificationCenter *center = NSNotificationCenter.defaultCenter;
    NSArray *events = @[kMRMediaRemoteNowPlayingInfoDidChangeNotification,
                        kMRMediaRemoteNowPlayingApplicationDidChangeNotification,
                        kMRMediaRemoteNowPlayingApplicationPlaybackStateDidChangeNotification];
    for (NSString *event in events) {
        [center addObserverForName:event object:nil queue:nil usingBlock:^(NSNotification *note) {
            dispatch_after(dispatch_time(DISPATCH_TIME_NOW, NSEC_PER_SEC / 10), _queue, ^{
                if (!_targetBundleIdentifiers.count &&
                    [note.name isEqualToString:kMRMediaRemoteNowPlayingApplicationPlaybackStateDidChangeNotification]) {
                    processPlaybackState(note.userInfo[@"kMRMediaRemotePlaybackStateUserInfoKey"]);
                } else {
                    fetchAndProcess(nil);
                }
            });
        }];
    }

    CFRunLoopRun();
}

static void controlAllowedSource(void (^send)(void)) {
    if (!_targetBundleIdentifiers.count) {
        send();
        return;
    }
    dispatch_semaphore_t done = dispatch_semaphore_create(0);
    MRMediaRemoteGetNowPlayingClient(_queue, ^(_MRNowPlayingClientProtobuf *client) {
        if (allowedSource(sourceIdentifier(client))) send();
        dispatch_semaphore_signal(done);
    });
    if (dispatch_semaphore_wait(done, dispatch_time(DISPATCH_TIME_NOW, NSEC_PER_SEC)) == 0) {
        dispatch_release(done);
    }
}

static void sendCommand(MRCommand command) {
    controlAllowedSource(^{
        MRMediaRemoteSendCommand(command, nil);
    });
}

void play(void) { sendCommand(kMRPlay); }
void pause_command(void) { sendCommand(kMRPause); }
void toggle_play_pause(void) { sendCommand(kMRTogglePlayPause); }
void next_track(void) { sendCommand(kMRNextTrack); }
void previous_track(void) { sendCommand(kMRPreviousTrack); }
void stop_command(void) { sendCommand(kMRStop); }

void update_player_state(void) {
    dispatch_semaphore_t semaphore = dispatch_semaphore_create(0);

    dispatch_async(_queue, ^{
        fetchAndProcess(^{
            dispatch_semaphore_signal(semaphore);
        });
    });

    dispatch_semaphore_wait(semaphore, dispatch_time(DISPATCH_TIME_NOW, 2 * NSEC_PER_SEC));
}

void set_time_from_env(void) {
    const char *timeStr = getenv("MEDIAREMOTE_SET_TIME");
    if (timeStr == NULL) {
        return;
    }

    double time = atof(timeStr);
    controlAllowedSource(^{
        MRMediaRemoteSetElapsedTime(time);
    });
}
