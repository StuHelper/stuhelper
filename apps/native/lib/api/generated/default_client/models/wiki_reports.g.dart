// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_reports.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiReports _$WikiReportsFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return WikiReports(
    items: (json['items'] as List<dynamic>)
        .map((e) => WikiReport.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$WikiReportsToJson(WikiReports instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?instance.nextCursor,
    };
