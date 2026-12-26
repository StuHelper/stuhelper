import 'package:dio/dio.dart';
import 'package:flutter/widgets.dart' hide Notification;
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

class StuHelperNativeMeEntry {
  const StuHelperNativeMeEntry({
    required this.routeName,
    required this.titleKey,
    this.capability,
  });

  final String routeName;
  final String titleKey;
  final String? capability;
}

typedef NotificationDestination = ({String route, Map<String, String> params});
typedef NotificationResolver = NotificationDestination? Function(
  Notification notification,
);

class StuHelperNativeExtension {
  const StuHelperNativeExtension({
    required this.id,
    this.routes = const {},
    this.meEntries = const [],
    this.i18nBundles = const {},
    this.binaryEndpoints = const [],
    this.onChallenge,
    this.extraHeaders,
    this.onSessionCleared,
    this.overlayBuilder,
    this.errorActionBuilder,
    this.communityLinkBuilders = const {},
    this.resourceBannerBuilder,
    this.onDeepLink,
    this.loginBuilder,
    this.resolveNotification,
    this.moderationModuleKeys = const {},
  });

  final String id;
  final Map<String, AppRouteMeta> routes;
  final List<StuHelperNativeMeEntry> meEntries;
  final Map<String, Map<String, String>> i18nBundles;
  final List<NativeBinaryEndpointSpec> binaryEndpoints;
  final Future<bool> Function(DioException error, Dio dio)? onChallenge;
  final Map<String, String> Function()? extraHeaders;
  final VoidCallback? onSessionCleared;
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
