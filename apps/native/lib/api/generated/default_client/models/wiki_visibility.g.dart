// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_visibility.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiVisibility _$WikiVisibilityFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'ai_hold',
      'revision',
      'state',
      'visible_descendants',
      'visible_direct_children',
    ],
    requiredKeys: const [
      'ai_hold',
      'revision',
      'state',
      'visible_descendants',
      'visible_direct_children',
    ],
    disallowNullValues: const [
      'ai_hold',
      'revision',
      'state',
      'visible_descendants',
      'visible_direct_children',
    ],
  );
  return WikiVisibility(
    aiHold: json['ai_hold'] as bool,
    revision: WikiVisibility._read_revision(json['revision']),
    state: json['state'] as String,
    visibleDescendants: WikiVisibility._read_visibleDescendants(
      json['visible_descendants'],
    ),
    visibleDirectChildren: WikiVisibility._read_visibleDirectChildren(
      json['visible_direct_children'],
    ),
  );
}

Map<String, dynamic> _$WikiVisibilityToJson(WikiVisibility instance) =>
    <String, dynamic>{
      'ai_hold': instance.aiHold,
      'revision': ?WikiVisibility._write_revision(instance.revision),
      'state': instance.state,
      'visible_descendants': ?WikiVisibility._write_visibleDescendants(
        instance.visibleDescendants,
      ),
      'visible_direct_children': ?WikiVisibility._write_visibleDirectChildren(
        instance.visibleDirectChildren,
      ),
    };
