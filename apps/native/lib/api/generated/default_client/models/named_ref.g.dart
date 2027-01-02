// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'named_ref.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

NamedRef _$NamedRefFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'filter_category_id',
      'filter_hidden',
      'id',
      'localized_names',
      'name',
    ],
    requiredKeys: const ['id', 'name'],
    disallowNullValues: const [
      'filter_category_id',
      'filter_hidden',
      'id',
      'localized_names',
      'name',
    ],
  );
  return NamedRef(
    filterCategoryId: json['filter_category_id'] as String?,
    filterHidden: json['filter_hidden'] as bool?,
    id: json['id'] as String,
    localizedNames: (json['localized_names'] as Map<String, dynamic>?)?.map(
      (k, e) => MapEntry(k, e as String),
    ),
    name: json['name'] as String,
  );
}

Map<String, dynamic> _$NamedRefToJson(NamedRef instance) => <String, dynamic>{
  'filter_category_id': ?instance.filterCategoryId,
  'filter_hidden': ?instance.filterHidden,
  'id': instance.id,
  'localized_names': ?instance.localizedNames,
  'name': instance.name,
};
