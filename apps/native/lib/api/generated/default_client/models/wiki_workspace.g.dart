// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_workspace.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiWorkspace _$WikiWorkspaceFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['edit_mode', 'items'],
    requiredKeys: const ['edit_mode', 'items'],
    disallowNullValues: const ['edit_mode', 'items'],
  );
  return WikiWorkspace(
    editMode: WikiWorkspace._read_editMode(json['edit_mode']),
    items: (json['items'] as List<dynamic>)
        .map((e) => WikiWork.fromJson(e as Map<String, dynamic>))
        .toList(),
  );
}

Map<String, dynamic> _$WikiWorkspaceToJson(WikiWorkspace instance) =>
    <String, dynamic>{
      'edit_mode': ?WikiWorkspace._write_editMode(instance.editMode),
      'items': instance.items.map((e) => e.toJson()).toList(),
    };
