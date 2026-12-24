// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'edit_favorite_folder_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

EditFavoriteFolderRequest _$EditFavoriteFolderRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['expected_revision', 'name', 'sort_order'],
    requiredKeys: const ['expected_revision'],
    disallowNullValues: const ['expected_revision', 'name', 'sort_order'],
  );
  return EditFavoriteFolderRequest(
    expectedRevision: EditFavoriteFolderRequest._read_expectedRevision(
      json['expected_revision'],
    ),
    name: json['name'] as String?,
    sortOrder: EditFavoriteFolderRequest._read_sortOrder(json['sort_order']),
  );
}

Map<String, dynamic> _$EditFavoriteFolderRequestToJson(
  EditFavoriteFolderRequest instance,
) => <String, dynamic>{
  'expected_revision': ?EditFavoriteFolderRequest._write_expectedRevision(
    instance.expectedRevision,
  ),
  'name': ?instance.name,
  'sort_order': ?EditFavoriteFolderRequest._write_sortOrder(instance.sortOrder),
};
