// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'community_linked_card.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CommunityLinkedCard _$CommunityLinkedCardFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'available',
      'code',
      'id',
      'kind',
      'meta',
      'route_hint',
      'subtitle',
      'title',
    ],
    requiredKeys: const ['available', 'id', 'kind', 'title'],
    disallowNullValues: const [
      'available',
      'code',
      'id',
      'kind',
      'meta',
      'route_hint',
      'subtitle',
      'title',
    ],
  );
  return CommunityLinkedCard(
    available: json['available'] as bool,
    code: json['code'] as String?,
    id: json['id'] as String,
    kind: json['kind'] as String,
    meta: json['meta'] as Map<String, dynamic>?,
    routeHint: json['route_hint'] as String?,
    subtitle: json['subtitle'] as String?,
    title: json['title'] as String,
  );
}

Map<String, dynamic> _$CommunityLinkedCardToJson(
  CommunityLinkedCard instance,
) => <String, dynamic>{
  'available': instance.available,
  'code': ?instance.code,
  'id': instance.id,
  'kind': instance.kind,
  'meta': ?instance.meta,
  'route_hint': ?instance.routeHint,
  'subtitle': ?instance.subtitle,
  'title': instance.title,
};
