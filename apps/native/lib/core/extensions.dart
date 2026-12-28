import 'package:dio/dio.dart';
import 'package:material_ui/material_ui.dart' hide Notification;
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../api/generated/api.dart';
import '../main.dart';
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
  profileIdentity('profile.identity'),
  profileServices('profile.services'),
  settingsSections('settings.sections');

  const MobileSlot(this.value);
  final String value;
}

enum MobileIcon {
  school(Icons.school_outlined),
  calendar(Icons.calendar_month_outlined),
  groups(Icons.groups_outlined),
  identity(Icons.badge_outlined),
  services(Icons.grid_view_outlined),
  card(Icons.credit_card_outlined),
  settings(Icons.settings_outlined),
  link(Icons.link),
  shield(Icons.shield_outlined),
  upload(Icons.cloud_upload_outlined),
  sync(Icons.sync),
  book(Icons.menu_book_outlined),
  edit(Icons.edit_outlined),
  post(Icons.forum_outlined);

  const MobileIcon(this.data);
  final IconData data;
}

class NativeSlotEntry {
  const NativeSlotEntry({
    required this.slot,
    required this.route,
    this.labelKey,
    required this.icon,
    required this.order,
    this.params = const {},
  });
  final MobileSlot slot;
  final String route;
  final String? labelKey;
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
    this.communityLinkBuilders = const {},
    this.communityTargets = const {},
    this.resourceBannerBuilder,
    this.onDeepLink,
    this.loginBuilder,
    this.resolveNotification,
    this.moderationModuleKeys = const {},
  });

  final String id;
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
  final Widget Function(BuildContext context, Object error, VoidCallback retry)?
  errorActionBuilder;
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
