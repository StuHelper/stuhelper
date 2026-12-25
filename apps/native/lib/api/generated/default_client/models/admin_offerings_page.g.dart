// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'admin_offerings_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AdminOfferingsPage _$AdminOfferingsPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return AdminOfferingsPage(
    items: (json['items'] as List<dynamic>)
        .map((e) => TermOffering.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$AdminOfferingsPageToJson(AdminOfferingsPage instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?instance.nextCursor,
    };
