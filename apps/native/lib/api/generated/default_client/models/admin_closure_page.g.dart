// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'admin_closure_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AdminClosurePage _$AdminClosurePageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return AdminClosurePage(
    items: (json['items'] as List<dynamic>)
        .map((e) => AdminClosureItem.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$AdminClosurePageToJson(AdminClosurePage instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?instance.nextCursor,
    };
