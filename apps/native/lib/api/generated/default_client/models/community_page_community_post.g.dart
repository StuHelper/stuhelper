// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'community_page_community_post.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CommunityPageCommunityPost _$CommunityPageCommunityPostFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['items', 'next_cursor'],
    requiredKeys: const ['items'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return CommunityPageCommunityPost(
    items: CommunityPageCommunityPost._read_items(json['items']),
    nextCursor: json['next_cursor'] as String?,
  );
}

Map<String, dynamic> _$CommunityPageCommunityPostToJson(
  CommunityPageCommunityPost instance,
) => <String, dynamic>{
  'items': ?CommunityPageCommunityPost._write_items(instance.items),
  'next_cursor': ?instance.nextCursor,
};
