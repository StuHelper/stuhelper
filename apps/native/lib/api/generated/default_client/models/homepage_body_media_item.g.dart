// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'homepage_body_media_item.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

HomepageBodyMediaItem _$HomepageBodyMediaItemFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const [
      'asset_url',
      'field',
      'height',
      'id',
      'kind',
      'link_url',
      'section_title',
      'title',
      'width',
    ],
    requiredKeys: const ['field', 'id', 'kind', 'link_url'],
    disallowNullValues: const [
      'asset_url',
      'field',
      'height',
      'id',
      'kind',
      'link_url',
      'section_title',
      'title',
      'width',
    ],
  );
  return HomepageBodyMediaItem(
    assetUrl: json['asset_url'] as String?,
    field: HomepageBodyMediaItem._read_field(json['field']),
    height: HomepageBodyMediaItem._read_height(json['height']),
    id: json['id'] as String,
    kind: HomepageBodyMediaItem._read_kind(json['kind']),
    linkUrl: json['link_url'] as String,
    sectionTitle: json['section_title'] as String?,
    title: json['title'] as String?,
    width: HomepageBodyMediaItem._read_width(json['width']),
  );
}

Map<String, dynamic> _$HomepageBodyMediaItemToJson(
  HomepageBodyMediaItem instance,
) => <String, dynamic>{
  'asset_url': ?instance.assetUrl,
  'field': ?HomepageBodyMediaItem._write_field(instance.field),
  'height': ?HomepageBodyMediaItem._write_height(instance.height),
  'id': instance.id,
  'kind': ?HomepageBodyMediaItem._write_kind(instance.kind),
  'link_url': instance.linkUrl,
  'section_title': ?instance.sectionTitle,
  'title': ?instance.title,
  'width': ?HomepageBodyMediaItem._write_width(instance.width),
};
