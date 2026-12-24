// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'community_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CommunityRequest _$CommunityRequestFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['category', 'kind', 'reason'],
    requiredKeys: const ['kind', 'reason'],
    disallowNullValues: const ['category', 'kind', 'reason'],
  );
  return CommunityRequest(
    category: json['category'] as String?,
    kind: CommunityRequest._read_kind(json['kind']),
    reason: json['reason'] as String,
  );
}

Map<String, dynamic> _$CommunityRequestToJson(CommunityRequest instance) =>
    <String, dynamic>{
      'category': ?instance.category,
      'kind': ?CommunityRequest._write_kind(instance.kind),
      'reason': instance.reason,
    };
