// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'authorize_decision_result.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AuthorizeDecisionResult _$AuthorizeDecisionResultFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['redirect_to'],
    requiredKeys: const ['redirect_to'],
    disallowNullValues: const ['redirect_to'],
  );
  return AuthorizeDecisionResult(redirectTo: json['redirect_to'] as String);
}

Map<String, dynamic> _$AuthorizeDecisionResultToJson(
  AuthorizeDecisionResult instance,
) => <String, dynamic>{'redirect_to': instance.redirectTo};
