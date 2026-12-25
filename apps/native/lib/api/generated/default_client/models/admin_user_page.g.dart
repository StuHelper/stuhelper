// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'admin_user_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AdminUserPage _$AdminUserPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return AdminUserPage(
    items: (json['items'] as List<dynamic>)
        .map((e) => AdminUserItem.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$AdminUserPageToJson(AdminUserPage instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?instance.nextCursor,
    };
