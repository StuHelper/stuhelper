// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'admin_app_quota_body.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AdminAppQuotaBody _$AdminAppQuotaBodyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['daily_quota', 'expected_revision', 'reason'],
    requiredKeys: const ['daily_quota', 'expected_revision'],
    disallowNullValues: const ['daily_quota', 'expected_revision', 'reason'],
  );
  return AdminAppQuotaBody(
    dailyQuota: AdminAppQuotaBody._read_dailyQuota(json['daily_quota']),
    expectedRevision: AdminAppQuotaBody._read_expectedRevision(
      json['expected_revision'],
    ),
    reason: json['reason'] as String?,
  );
}

Map<String, dynamic> _$AdminAppQuotaBodyToJson(AdminAppQuotaBody instance) =>
    <String, dynamic>{
      'daily_quota': ?AdminAppQuotaBody._write_dailyQuota(instance.dailyQuota),
      'expected_revision': ?AdminAppQuotaBody._write_expectedRevision(
        instance.expectedRevision,
      ),
      'reason': ?instance.reason,
    };
