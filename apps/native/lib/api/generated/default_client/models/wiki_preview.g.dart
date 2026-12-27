// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_preview.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiPreview _$WikiPreviewFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['images', 'nodes', 'resolved_links', 'toc'],
    requiredKeys: const ['images', 'nodes', 'resolved_links', 'toc'],
    disallowNullValues: const ['images', 'nodes', 'resolved_links', 'toc'],
  );
  return WikiPreview(
    images: (json['images'] as List<dynamic>)
        .map((e) => WikiPreviewImage.fromJson(e as Map<String, dynamic>))
        .toList(),
    nodes: (json['nodes'] as List<dynamic>)
        .map((e) => WikiNode.fromJson(e as Map<String, dynamic>))
        .toList(),
    resolvedLinks: (json['resolved_links'] as List<dynamic>)
        .map((e) => WikiResolvedLink.fromJson(e as Map<String, dynamic>))
        .toList(),
    toc: (json['toc'] as List<dynamic>)
        .map((e) => WikiHeading.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$WikiPreviewToJson(WikiPreview instance) =>
    <String, dynamic>{
      'images': instance.images.map((e) => e.toJson()).toList(),
      'nodes': instance.nodes.map((e) => e.toJson()).toList(),
      'resolved_links': instance.resolvedLinks.map((e) => e.toJson()).toList(),
      'toc': instance.toc.map((e) => e.toJson()).toList(),
    };
