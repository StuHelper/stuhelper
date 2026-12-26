// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_impact.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiImpact _$WikiImpactFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['visible_descendants', 'visible_direct_children'],
    requiredKeys: const ['visible_descendants', 'visible_direct_children'],
    disallowNullValues: const [
      'visible_descendants',
      'visible_direct_children',
    ],
  );
  return WikiImpact(
    visibleDescendants: WikiImpact._read_visibleDescendants(
      json['visible_descendants'],
    ),
    visibleDirectChildren: WikiImpact._read_visibleDirectChildren(
      json['visible_direct_children'],
    ),
  );
}

Map<String, dynamic> _$WikiImpactToJson(WikiImpact instance) =>
    <String, dynamic>{
      'visible_descendants': ?WikiImpact._write_visibleDescendants(
        instance.visibleDescendants,
      ),
      'visible_direct_children': ?WikiImpact._write_visibleDirectChildren(
        instance.visibleDirectChildren,
      ),
    };
