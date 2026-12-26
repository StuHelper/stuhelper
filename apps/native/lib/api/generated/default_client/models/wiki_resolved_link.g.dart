// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_resolved_link.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiResolvedLink _$WikiResolvedLinkFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['available', 'short_code', 'slug', 'title'],
    requiredKeys: const ['available', 'short_code'],
    disallowNullValues: const ['available', 'short_code', 'slug', 'title'],
  );
  return WikiResolvedLink(
    available: json['available'] as bool,
    shortCode: json['short_code'] as String,
    slug: json['slug'] as String?,
    title: json['title'] as String?,
  );
}

Map<String, dynamic> _$WikiResolvedLinkToJson(WikiResolvedLink instance) =>
    <String, dynamic>{
      'available': instance.available,
      'short_code': instance.shortCode,
      'slug': ?instance.slug,
      'title': ?instance.title,
    };
