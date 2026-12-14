// Copyright 2026 Rafail Andreou. SPDX-License-Identifier: GPL-2.0-only
import 'dart:convert';
import 'dart:ffi' show DynamicLibrary;
import 'dart:io';

import 'package:drift/native.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mindful/core/database/app_database.dart';
import 'package:mindful/core/services/drift_db_service.dart';
import 'package:mindful/core/services/method_channel_service.dart';
import 'package:mindful/core/utils/default_models_utils.dart';
import 'package:mindful/l10n/generated/app_localizations.dart';
import 'package:mindful/providers/restrictions/wellbeing_provider.dart';
import 'package:mindful/providers/system/permissions_provider.dart';
import 'package:mindful/ui/screens/websites_blocking/websites_blocking_screen.dart';
import 'package:sqlite3/open.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  if (Platform.isLinux) {
    open.overrideFor(
      OperatingSystem.linux,
      () => DynamicLibrary.open('libsqlite3.so.0'),
    );
  }

  for (final hasPermission in [true, false]) {
    testWidgets(
      'disable NSFW block with accessibility permission $hasPermission',
      (tester) async {
        final db = AppDatabase(NativeDatabase.memory());
        DriftDbService.instance.driftDb = db;
        final updates = <Map<String, dynamic>>[];
        const channel = MethodChannel('com.mindful.android.methodchannel.fg');
        final messenger = tester.binding.defaultBinaryMessenger;
        messenger.setMockMethodCallHandler(channel, (call) async {
          if (call.method == 'getDeviceInfo') {
            return {'sdkVersion': 34, 'mindfulVersion': '1.7.6'};
          }
          if (call.method == 'updateWellBeingSettings') {
            updates.add(
              jsonDecode(call.arguments as String) as Map<String, dynamic>,
            );
            return null;
          }
          return hasPermission;
        });
        const filter = MethodChannel('com.mindful.android.adultFilter');
        messenger.setMockMethodCallHandler(filter, (_) async => null);
        addTearDown(() => messenger.setMockMethodCallHandler(filter, null));
        const remote = MethodChannel('com.mindful.android.remote');
        messenger.setMockMethodCallHandler(remote, (call) async {
          expect(call.method, 'setLocalAdultFilter');
          return true;
        });
        addTearDown(() => messenger.setMockMethodCallHandler(remote, null));
        await MethodChannelService.instance.init();
        final container = ProviderContainer();
        addTearDown(() async {
          container.dispose();
          messenger.setMockMethodCallHandler(channel, null);
          await db.close();
        });
        await tester.runAsync(() async {
          await db.uniqueRecordsDao.saveWellBeingSettings(
            defaultWellbeingModel.copyWith(
              blockNsfwSites: true,
              blockedWebsites: ['regular.example.com'],
              nsfwWebsites: ['custom.example.com'],
            ),
          );
          container.read(wellBeingProvider);
          final deadline = DateTime.now().add(const Duration(seconds: 5));
          while (!container.read(wellBeingProvider).blockNsfwSites) {
            if (DateTime.now().isAfter(deadline)) {
              fail('Saved wellbeing settings did not load');
            }
            await Future<void>.delayed(const Duration(milliseconds: 1));
          }
          await container
              .read(permissionProvider.notifier)
              .fetchPermissionsStatus();
        });
        await tester.pumpWidget(
          UncontrolledProviderScope(
            container: container,
            child: const MaterialApp(
              supportedLocales: AppLocalizations.supportedLocales,
              localizationsDelegates: [
                AppLocalizations.delegate,
                GlobalMaterialLocalizations.delegate,
                GlobalWidgetsLocalizations.delegate,
                GlobalCupertinoLocalizations.delegate,
              ],
              home: WebsitesBlockingScreen(),
            ),
          ),
        );
        await tester.pumpAndSettle();
        expect(tester.widget<Switch>(find.byType(Switch)).value, isTrue);
        final toggle = find.text('Block Nsfw');
        await tester.ensureVisible(toggle);
        await tester.tap(toggle);
        await tester.pumpAndSettle();
        expect(tester.widget<Switch>(find.byType(Switch)).value, isFalse);
        expect(find.byType(AlertDialog), findsNothing);
        expect(container.read(wellBeingProvider).blockNsfwSites, isFalse);
        await tester.runAsync(() async {
          final saved = await db.uniqueRecordsDao.loadWellBeingSettings();
          expect(saved.blockNsfwSites, isFalse);
          expect(saved.blockedWebsites, ['regular.example.com']);
          expect(saved.nsfwWebsites, ['custom.example.com']);
        });
        expect(updates.last['blockNsfwSites'], isFalse);
        // Switching back on needs permission and no longer shows an irreversible warning.
        await tester.tap(toggle);
        await tester.pumpAndSettle();
        expect(container.read(wellBeingProvider).blockNsfwSites, hasPermission);
        expect(find.byType(AlertDialog), findsNothing);
        await tester.runAsync(() async {
          final saved = await db.uniqueRecordsDao.loadWellBeingSettings();
          expect(saved.blockNsfwSites, hasPermission);
        });
        expect(tester.takeException(), isNull);
        await tester.pumpWidget(const SizedBox.shrink());
        await tester.pumpAndSettle();
      },
    );
  }
}
