// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'validation_issue.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ValidationIssue _$ValidationIssueFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['code', 'locale', 'message'],
    requiredKeys: const ['code', 'message'],
    disallowNullValues: const ['code', 'locale', 'message'],
  );
  return ValidationIssue(
    code: json['code'] as String,
    locale: json['locale'] as String?,
    message: json['message'] as String,
  );
}

Map<String, dynamic> _$ValidationIssueToJson(ValidationIssue instance) =>
    <String, dynamic>{
      'code': instance.code,
      'locale': ?instance.locale,
      'message': instance.message,
    };
