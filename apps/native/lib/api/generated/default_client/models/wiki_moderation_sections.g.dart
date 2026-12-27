// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_moderation_sections.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiModerationSections _$WikiModerationSectionsFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['items'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items'],
  );
  return WikiModerationSections(
    items: (json['items'] as List<dynamic>)
        .map((e) => ModerationSection.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$WikiModerationSectionsToJson(
  WikiModerationSections instance,
) => <String, dynamic>{'items': instance.items.map((e) => e.toJson()).toList()};
