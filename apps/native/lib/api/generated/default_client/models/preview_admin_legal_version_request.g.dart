// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'preview_admin_legal_version_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PreviewAdminLegalVersionRequest _$PreviewAdminLegalVersionRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['effective_date'],
    disallowNullValues: const ['effective_date'],
  );
  return PreviewAdminLegalVersionRequest(
    effectiveDate: json['effective_date'] as String?,
  );
}

Map<String, dynamic> _$PreviewAdminLegalVersionRequestToJson(
  PreviewAdminLegalVersionRequest instance,
) => <String, dynamic>{'effective_date': ?instance.effectiveDate};
