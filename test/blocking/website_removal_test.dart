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
import 'package:mindful/core/utils/default_models_utils.dart';
import 'package:mindful/l10n/generated/app_localizations.dart';
import 'package:mindful/providers/restrictions/wellbeing_provider.dart';
import 'package:mindful/ui/screens/websites_blocking/sliver_blocked_websites_list.dart';
import 'package:sqlite3/open.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  if (Platform.isLinux) {
    open.overrideFor(
      OperatingSystem.linux,
      () => DynamicLibrary.open('libsqlite3.so.0'),
    );
  }

  for (final category in ['regular', 'adult', 'both']) {
    testWidgets('remove an existing $category website and persist the change', (
      tester,
    ) async {
      const host = 'remove.example.com';
      const keep = 'keep.example.com';
      final db = AppDatabase(NativeDatabase.memory());
      DriftDbService.instance.driftDb = db;
      final updates = <Map<String, dynamic>>[];
      const channel = MethodChannel('com.mindful.android.methodchannel.fg');
      final messenger = tester.binding.defaultBinaryMessenger;
      messenger.setMockMethodCallHandler(channel, (call) async {
        if (call.method == 'updateWellBeingSettings') {
          updates.add(
            jsonDecode(call.arguments as String) as Map<String, dynamic>,
          );
        }
        return null;
      });
      final container = ProviderContainer();
      addTearDown(() async {
        container.dispose();
        messenger.setMockMethodCallHandler(channel, null);
        await db.close();
      });
      await tester.runAsync(() async {
        await db.uniqueRecordsDao.saveWellBeingSettings(
          defaultWellbeingModel.copyWith(
            blockedWebsites: [keep, if (category != 'adult') host],
            nsfwWebsites: [if (category != 'regular') host],
          ),
        );
        final loaded = container.listen(wellBeingProvider, (_, __) {});
        // Wait for the real notifier to load saved settings and attach its listener.
        while (!container
            .read(wellBeingProvider)
            .blockedWebsites
            .contains(keep)) {
          await Future<void>.delayed(const Duration(milliseconds: 1));
        }
        loaded.close();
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
            home: Scaffold(
              body: CustomScrollView(slivers: [SliverBlockedWebsitesList()]),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text(host), findsOneWidget);
      await tester.drag(find.text(host), const Offset(-500, 0));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Remove'));
      await tester.pumpAndSettle();
      expect(find.text(host), findsNothing);
      expect(find.text(keep), findsOneWidget);
      final state = container.read(wellBeingProvider);
      expect(state.blockedWebsites, [keep]);
      expect(state.nsfwWebsites, isEmpty);
      await tester.runAsync(() async {
        final saved = await db.uniqueRecordsDao.loadWellBeingSettings();
        expect(saved.blockedWebsites, [keep]);
        expect(saved.nsfwWebsites, isEmpty);
      });
      expect(updates.last['blockedWebsites'], [keep]);
      expect(updates.last['nsfwWebsites'], isEmpty);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
      await tester.pumpAndSettle();
    });
  }
}
