// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_node.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiNode _$WikiNodeFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'align',
      'alt',
      'anchor',
      'asset_id',
      'checked',
      'fragment',
      'href',
      'index',
      'language',
      'level',
      'ordered',
      'parent_index',
      'short_code',
      'start',
      'text',
      'type',
    ],
    requiredKeys: const ['index', 'parent_index', 'type'],
    disallowNullValues: const [
      'align',
      'alt',
      'anchor',
      'asset_id',
      'checked',
      'fragment',
      'href',
      'index',
      'language',
      'level',
      'ordered',
      'parent_index',
      'short_code',
      'start',
      'text',
      'type',
    ],
  );
  return WikiNode(
    align: json['align'] as String?,
    alt: json['alt'] as String?,
    anchor: json['anchor'] as String?,
    assetId: json['asset_id'] as String?,
    checked: json['checked'] as bool?,
    fragment: json['fragment'] as String?,
    href: json['href'] as String?,
    index: WikiNode._read_index(json['index']),
    language: json['language'] as String?,
    level: WikiNode._read_level(json['level']),
    ordered: json['ordered'] as bool?,
    parentIndex: WikiNode._read_parentIndex(json['parent_index']),
    shortCode: json['short_code'] as String?,
    start: WikiNode._read_start(json['start']),
    text: json['text'] as String?,
    type: WikiNode._read_type(json['type']),
  );
}

Map<String, dynamic> _$WikiNodeToJson(WikiNode instance) => <String, dynamic>{
  'align': ?instance.align,
  'alt': ?instance.alt,
  'anchor': ?instance.anchor,
  'asset_id': ?instance.assetId,
  'checked': ?instance.checked,
  'fragment': ?instance.fragment,
  'href': ?instance.href,
  'index': ?WikiNode._write_index(instance.index),
  'language': ?instance.language,
  'level': ?WikiNode._write_level(instance.level),
  'ordered': ?instance.ordered,
  'parent_index': ?WikiNode._write_parentIndex(instance.parentIndex),
  'short_code': ?instance.shortCode,
  'start': ?WikiNode._write_start(instance.start),
  'text': ?instance.text,
  'type': ?WikiNode._write_type(instance.type),
};
