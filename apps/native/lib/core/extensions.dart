import 'package:dio/dio.dart';
import 'package:material_ui/material_ui.dart' hide Notification;
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../api/generated/api.dart';
import '../main.dart';
import '../theme/icons.gen.dart';
import 'router.dart';
import 'session_controller.dart';

class NativeBinaryEndpointSpec {
  const NativeBinaryEndpointSpec({
    required this.method,
    required this.template,
    this.download = false,
  });

  final String method; // 'GET' | 'POST'
  final String template;
  final bool download;
}

enum MobileSlot {
  homeServices('home.services'),
  squareSections('square.sections'),
  groupsDirectory('groups.directory'),
  composeActions('compose.actions'),
  scheduleActions('schedule.actions'),
  meSummary('me.summary'),
  profileIdentity('profile.identity'),
  profileServices('profile.services'),
  settingsSections('settings.sections');

  const MobileSlot(this.value);
  final String value;
}

enum MobileIcon {
  school(ShIconName.graduationCap),
  calendar(ShIconName.calendarDays),
  groups(ShIconName.usersRound),
  identity(ShIconName.idCard),
  services(ShIconName.layoutGrid),
  card(ShIconName.wallet),
  settings(ShIconName.settings),
  link(ShIconName.link2),
  shield(ShIconName.shield),
  upload(ShIconName.cloudUpload),
  sync(ShIconName.refreshCw),
  book(ShIconName.bookOpen),
  edit(ShIconName.penLine),
  post(ShIconName.feather),
  sparkles(ShIconName.sparkles);

  const MobileIcon(this.glyph);
  final ShIconName glyph;
}

typedef HomeService = ({
  String title,
  ShIconName icon,
  VoidCallback open,
  NativeSlotEntry? entry,
});

enum NativeSlotStatus { neutral, verified, pending, warning }

class NativeSlotEntry {
  const NativeSlotEntry({
    required this.slot,
    required this.route,
    this.labelKey,
    this.shortLabelKey,
    this.subtitleKey,
    this.badgeKey,
    this.status = NativeSlotStatus.neutral,
    this.summaryBuilder,
    required this.icon,
    required this.order,
    this.params = const {},
  });
  final MobileSlot slot;
  final String route;
  final String? shortLabelKey;
  final String? labelKey, subtitleKey, badgeKey;
  final NativeSlotStatus status;
  // Optional profile summary. Built only within a protected content scope.
  final WidgetBuilder? summaryBuilder;
  final MobileIcon icon;
  final int order;
  final Map<String, String> params;
}

typedef NotificationDestination = ({String route, Map<String, String> params});
typedef NotificationResolver = NotificationDestination? Function(
  Notification notification,
);

typedef DefaultSchoolResolver = Future<Iterable<String>> Function(
  SessionController session,
);

typedef ProtectedContentBuilder = Widget Function(
  BuildContext context,
  Widget child, {
  required bool sliver,
  required bool active,
});

class StuHelperNativeExtension {
  const StuHelperNativeExtension({
    required this.id,
    this.routes = const {},
    this.entries = const [],
    this.i18nBundles = const {},
    this.binaryEndpoints = const [],
    this.onChallenge,
    this.extraHeaders,
    this.onSessionCleared,
    this.overlayBuilder,
    this.protectedContentBuilder,
    this.resolveDefaultSchool,
    this.errorActionBuilder,
    this.eligibilityBannerBuilder,
    this.communityLinkBuilders = const {},
    this.communityTargets = const {},
    this.resourceBannerBuilder,
    this.onDeepLink,
    this.loginBuilder,
    this.resolveNotification,
    this.moderationModuleKeys = const {},
    this.groupCardCapability,
  });

  final String id;
  final String? groupCardCapability;
  final Map<String, AppRouteMeta> routes;
  final List<NativeSlotEntry> entries;
  final Map<String, Map<String, String>> i18nBundles;
  final List<NativeBinaryEndpointSpec> binaryEndpoints;
  final Future<bool> Function(DioException error, Dio dio)? onChallenge;
  final Map<String, String> Function()? extraHeaders;
  final VoidCallback? onSessionCleared;
  final DefaultSchoolResolver? resolveDefaultSchool;
  final ProtectedContentBuilder? protectedContentBuilder;
  final Widget Function(BuildContext context, Widget child)? overlayBuilder;
  final Widget? Function(
    BuildContext context,
    Object error,
    VoidCallback retry,
  )?
  errorActionBuilder;
  final Widget? Function(
    BuildContext context,
    Object error,
    VoidCallback retry,
  )?
  eligibilityBannerBuilder;
  final Map<
    String,
    Widget Function(
      BuildContext context,
      CommunityLinkedCard card,
      String? school,
    )
  >
  communityLinkBuilders;
  final Map<
    String,
    ({
      String labelKey,
      Future<List<({String id, String name})>> Function(
        BuildContext context,
        String school,
        String? q,
        String? id,
      )
      search,
    })
  >
  communityTargets;
  final Widget Function(
    BuildContext context,
    Resource resource,
    VoidCallback reload,
  )?
  resourceBannerBuilder;
  final Widget? Function(BuildContext)? loginBuilder;
  final NotificationResolver? resolveNotification;
  final Map<String, String> moderationModuleKeys;
  final Future<bool> Function(Uri uri, SessionController session)? onDeepLink;
}

final extensionsProvider = Provider<List<StuHelperNativeExtension>>(
  (_) => const [],
);

Widget createStuHelperApp({
  List<StuHelperNativeExtension> extensions = const [],
}) => ProviderScope(
  overrides: [extensionsProvider.overrideWithValue(extensions)],
  child: StuHelperApp(extensions: extensions),
);
